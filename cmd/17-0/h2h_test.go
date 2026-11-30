package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/headtohead"
)

const h2hQueuePath = "/api/h2h/queue"

func h2hTestSetup(t *testing.T, dsn string) (*accountHTTP, *http.ServeMux, *h2hAPI) {
	t.Helper()
	return h2hTestSetupWith(t, dsn, nil)
}

func h2hTestSetupWith(t *testing.T, dsn string, configure func(*h2hAPI)) (*accountHTTP, *http.ServeMux, *h2hAPI) {
	t.Helper()
	gameFixture(t)
	index, err := catalog.Load("", os.Getenv("CATALOG_SEED_PATH"), os.Getenv("CATALOG_SEED_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	a, mux := accountTestOpen(t, dsn)
	api, err := newH2H(t.Context(), a, index)
	if err != nil {
		t.Fatal(err)
	}
	api.allowLegacyQueue = true // exercise existing Standard match behavior as well as Pro
	if configure != nil {
		configure(api)
	}
	registerH2H(mux, api)
	return a, mux, api
}

func h2hRequest[T any](t *testing.T, mux http.Handler, method, path string, body any, cookie *http.Cookie, status int) T {
	t.Helper()
	w := accountRequest(mux, method, path, body, cookie)
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s %s: wanted %d/no-store, got %d %s", method, path, status, w.Code, w.Body.String())
	}
	var out T
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func h2hAccount(t *testing.T, mux http.Handler) (testAccount, *http.Cookie) {
	t.Helper()
	return accountCreated(t, accountRequest(mux, "POST", "/api/identity/create", struct{}{}, nil), 201)
}

func TestH2HPostgresExpiredQueueEntryCannotMatch(t *testing.T) {
	a, mux, _ := h2hTestSetup(t, accountTestDSN(t))
	first, one := h2hAccount(t, mux)
	_, two := h2hAccount(t, mux)
	queue := func(method string, cookie *http.Cookie) headtohead.QueueStatus {
		return h2hRequest[headtohead.QueueStatus](t, mux, method, h2hQueuePath, nil, cookie, 200)
	}
	if q := queue("POST", one); q.Status != "waiting" {
		t.Fatal(q)
	}
	if _, err := a.db.Exec(`UPDATE h2h_queue SET expires_at=clock_timestamp()-interval '1 second' WHERE player_id=(SELECT id FROM players WHERE handle=$1)`, first.Handle); err != nil {
		t.Fatal(err)
	}
	if q := queue("PUT", one); q.Status != "idle" {
		t.Fatalf("heartbeat resurrected an expired entry: %+v", q)
	}
	if q := queue("POST", two); q.Status != "waiting" || q.MatchID != "" {
		t.Fatalf("matched abandoned entrant: %+v", q)
	}
	if q := queue("GET", one); q.Status != "idle" {
		t.Fatal(q)
	}
	if q := queue("POST", one); q.Status != "matched" || q.MatchID == "" {
		t.Fatalf("explicit rejoin did not match: %+v", q)
	}
}

func TestH2HPostgresHeartbeatRenewsWithoutMovingQueuePosition(t *testing.T) {
	a, mux, _ := h2hTestSetup(t, accountTestDSN(t))
	player, cookie := h2hAccount(t, mux)
	h2hRequest[headtohead.QueueStatus](t, mux, "POST", h2hQueuePath, nil, cookie, 200)
	var joined, short, renewedAt, renewedExpiry time.Time
	const times = `SELECT joined_at, expires_at FROM h2h_queue JOIN players ON player_id=id WHERE handle=$1`
	if _, err := a.db.Exec(`UPDATE h2h_queue SET expires_at=clock_timestamp()+interval '10 seconds'`); err != nil {
		t.Fatal(err)
	}
	if err := a.db.QueryRow(times, player.Handle).Scan(&joined, &short); err != nil {
		t.Fatal(err)
	}
	if q := h2hRequest[headtohead.QueueStatus](t, mux, "PUT", h2hQueuePath, nil, cookie, 200); q.Status != "waiting" {
		t.Fatal(q)
	}
	if err := a.db.QueryRow(times, player.Handle).Scan(&renewedAt, &renewedExpiry); err != nil {
		t.Fatal(err)
	}
	if !joined.Equal(renewedAt) || !renewedExpiry.After(short) {
		t.Fatalf("heartbeat changed FIFO or failed to extend expiry")
	}
}

func TestH2HPostgresQueueAndDeadlineRecovery(t *testing.T) {
	dsn := accountTestDSN(t)
	a, mux, _ := h2hTestSetup(t, dsn)
	alice, aliceCookie := h2hAccount(t, mux)
	bob, bobCookie := h2hAccount(t, mux)
	_, visitor := h2hAccount(t, mux)
	queue := func(method string, c *http.Cookie) headtohead.QueueStatus {
		return h2hRequest[headtohead.QueueStatus](t, mux, method, h2hQueuePath, nil, c, 200)
	}
	h2hRequest[any](t, mux, "POST", h2hQueuePath, nil, nil, 401)
	if q := queue("POST", aliceCookie); q.Status != "waiting" {
		t.Fatal(q)
	}
	if q := queue("POST", aliceCookie); q.Status != "waiting" {
		t.Fatal(q)
	}
	if q := queue("DELETE", aliceCookie); q.Status != "idle" {
		t.Fatal(q)
	}
	if q := queue("POST", aliceCookie); q.Status != "waiting" {
		t.Fatal(q)
	}
	a.close()
	a, mux, _ = h2hTestSetup(t, dsn)
	if q := queue("GET", aliceCookie); q.Status != "waiting" {
		t.Fatal(q)
	}
	q := queue("POST", bobCookie)
	if q.Status != "matched" || q.MatchID == "" || queue("DELETE", aliceCookie) != q || queue("POST", bobCookie) != q {
		t.Fatalf("match claim: %+v", q)
	}
	path := "/api/h2h/matches/" + q.MatchID
	h2hRequest[any](t, mux, "GET", path, nil, visitor, 404)
	initial := h2hRequest[h2hMatchView](t, mux, "GET", path, nil, aliceCookie, 200)
	var dbNow time.Time
	if err := a.db.QueryRow(`SELECT clock_timestamp()`).Scan(&dbNow); err != nil {
		t.Fatal(err)
	}
	remaining := initial.Deadline.Sub(dbNow)
	if initial.Opponent != bob.Handle || initial.Status != "drafting" || initial.Result != nil || remaining < 50*time.Second || remaining > time.Minute {
		t.Fatalf("initial match: %+v", initial)
	}
	alternatives := initial.Draft.Choices["WR2"]
	if len(alternatives) < 2 {
		t.Fatal("fixture requires two WR choices")
	}
	pick := headtohead.Pick{Slot: "WR2", PlayerID: alternatives[1].ID}
	h2hRequest[any](t, mux, "POST", path+"/pick", headtohead.Pick{Slot: "WR2", PlayerID: "not-an-option"}, aliceCookie, 422)
	cross := httptest.NewRequest("POST", "https://game.example"+h2hQueuePath, nil)
	cross.Header.Set("Origin", "https://other.example")
	cross.AddCookie(aliceCookie)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, cross)
	if w.Code != 403 {
		t.Fatalf("cross origin: %d", w.Code)
	}
	chosen := h2hRequest[h2hMatchView](t, mux, "POST", path+"/pick", pick, aliceCookie, 200)
	if chosen.Draft.Revision != 1 || chosen.Draft.Roster[3].Pick == nil || chosen.Draft.Roster[3].Pick.Player.ID != pick.PlayerID {
		t.Fatalf("explicit pick not retained: %+v", chosen.Draft)
	}
	retry := h2hRequest[h2hMatchView](t, mux, "POST", path+"/pick", pick, aliceCookie, 200)
	if !reflect.DeepEqual(retry, chosen) {
		t.Fatal("duplicate command changed draft")
	}
	h2hRequest[any](t, mux, "POST", path+"/pick", headtohead.Pick{Slot: "QB"}, aliceCookie, 409)
	other := h2hRequest[h2hMatchView](t, mux, "GET", path, nil, bobCookie, 200)
	if other.Draft.Revision != 0 || other.Result != nil || other.OpponentReady || other.Opponent != alice.Handle {
		t.Fatal("opponent saw private draft state")
	}
	if _, err := a.db.Exec(`UPDATE h2h_matches SET deadline=clock_timestamp()-interval '1 second' WHERE id=$1`, q.MatchID); err != nil {
		t.Fatal(err)
	}
	a.close()
	a, mux, api := h2hTestSetup(t, dsn)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); api.run(ctx) }()
	defer func() { cancel(); <-done }()
	limit := time.Now().Add(4 * time.Second)
	for queue("GET", aliceCookie).Status != "settled" {
		if time.Now().After(limit) {
			t.Fatal("restart worker did not settle disconnected match")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Late picks and repeated reads must never alter the committed game.
	ready := h2hRequest[h2hMatchView](t, mux, "POST", path+"/pick", headtohead.Pick{Revision: 1, Slot: "QB", PlayerID: "late"}, aliceCookie, 200)
	if ready.Status != "settled" || ready.Result == nil || ready.Draft.Revision != 1 || ready.Draft.Roster[3].Pick.Player.ID != pick.PlayerID {
		t.Fatalf("settlement lost locked pick: %+v", ready)
	}
	for _, r := range [][]gameSlot{ready.Draft.Roster, ready.Result.OpponentRoster} {
		seen := map[string]bool{}
		if len(r) != 7 {
			t.Fatal("not seven picks")
		}
		for _, slot := range r {
			if slot.Pick == nil || seen[slot.Pick.Player.ID] {
				t.Fatalf("invalid auto-pick: %+v", slot)
			}
			seen[slot.Pick.Player.ID] = true
		}
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			w := accountRequest(mux, "GET", path, nil, bobCookie)
			var match h2hMatchView
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &match) != nil || match.Result == nil || match.Result.Winner != ready.Result.Winner {
				t.Errorf("unstable replay: %d %s", w.Code, w.Body)
			}
		})
	}
	wg.Wait()
	var count, wins, losses, sum int
	if err := a.db.QueryRow(`SELECT count(*),sum(wins),sum(losses),sum(score) FROM players WHERE handle IN ($1,$2)`, alice.Handle, bob.Handle).Scan(&count, &wins, &losses, &sum); err != nil {
		t.Fatal(err)
	}
	if count != 2 || wins != 1 || losses != 1 || sum != 2000 {
		t.Fatalf("invalid standings: %d %d %d %d", count, wins, losses, sum)
	}
	board := h2hRequest[testLeaderboard](t, mux, "GET", leaderboardURL, nil, nil, 200)
	if len(board.Entries) != 3 {
		t.Fatalf("unexpected Pro board: %+v", board)
	}
	for _, row := range board.Entries {
		if row.Score != 1000 || row.Wins != 0 || row.Losses != 0 {
			t.Fatalf("legacy settlement leaked onto Pro leaderboard: %+v", row)
		}
	}
	if err := a.db.QueryRow(`SELECT count(*) FROM h2h_rating_events WHERE match_id=$1`, q.MatchID).Scan(&count); err != nil || count != 2 {
		t.Fatalf("rating events: %d %v", count, err)
	}
}

func TestH2HPostgresConcurrentQueueAndPicks(t *testing.T) {
	a, mux, _ := h2hTestSetup(t, accountTestDSN(t))
	_, one := h2hAccount(t, mux)
	_, two := h2hAccount(t, mux)
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			c := one
			if i%2 != 0 {
				c = two
			}
			if w := accountRequest(mux, "POST", h2hQueuePath, nil, c); w.Code != 200 {
				t.Errorf("join: %d %s", w.Code, w.Body)
			}
		})
	}
	wg.Wait()
	q1 := h2hRequest[headtohead.QueueStatus](t, mux, "GET", h2hQueuePath, nil, one, 200)
	q2 := h2hRequest[headtohead.QueueStatus](t, mux, "GET", h2hQueuePath, nil, two, 200)
	if q1.Status != "matched" || q1 != q2 {
		t.Fatalf("different claims: %+v %+v", q1, q2)
	}
	var count int
	if err := a.db.QueryRow(`SELECT count(*) FROM h2h_matches`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("created %d matches: %v", count, err)
	}
	path := "/api/h2h/matches/" + q1.MatchID
	// Advance both to six picks, then race final submissions in PostgreSQL.
	last := map[*http.Cookie]headtohead.Pick{}
	for _, c := range []*http.Cookie{one, two} {
		for i := range 7 {
			view := h2hRequest[h2hMatchView](t, mux, "GET", path, nil, c, 200)
			slot := slices.IndexFunc(view.Draft.Roster, func(s gameSlot) bool { return len(view.Draft.Choices[s.Slot]) > 0 })
			if slot < 0 {
				t.Fatal("no pick")
			}
			p := headtohead.Pick{Revision: i, Slot: view.Draft.Roster[slot].Slot}
			if i == 6 {
				last[c] = p
				break
			}
			h2hRequest[h2hMatchView](t, mux, "POST", path+"/pick", p, c, 200)
		}
	}
	for c, p := range last {
		wg.Go(func() {
			if w := accountRequest(mux, "POST", path+"/pick", p, c); w.Code != 200 {
				t.Errorf("last pick: %d %s", w.Code, w.Body)
			}
		})
	}
	wg.Wait()
	for _, c := range []*http.Cookie{one, two} {
		v := h2hRequest[h2hMatchView](t, mux, "GET", path, nil, c, 200)
		if v.Status != "settled" || v.Draft.Revision != 7 || v.Result == nil || !v.Deadline.After(time.Now()) {
			t.Fatalf("early settlement failed: %+v", v)
		}
	}
	if err := a.db.QueryRow(`SELECT count(*) FROM h2h_rating_events WHERE match_id=$1`, q1.MatchID).Scan(&count); err != nil || count != 2 {
		t.Fatalf("rating events: %d %v", count, err)
	}
}

func TestH2HPostgresUnrankedAcceptanceTransaction(t *testing.T) {
	a, mux, api := h2hTestSetup(t, accountTestDSN(t))
	alice, aliceCookie := h2hAccount(t, mux)
	bob, bobCookie := h2hAccount(t, mux)
	if err := migrateSocial(t.Context(), a.db); err != nil {
		t.Fatal(err)
	}
	registerSocial(mux, a, api.createUnrankedMatch)
	before := h2hRequest[testLeaderboard](t, mux, "GET", leaderboardURL, nil, nil, 200)
	h2hRequest[headtohead.QueueStatus](t, mux, "POST", h2hQueuePath+"?mode=pro", nil, aliceCookie, 200)
	c := h2hRequest[struct {
		ID string `json:"id"`
	}](t, mux, "POST", "/api/h2h/challenges", map[string]string{"handle": bob.Handle}, aliceCookie, 201)
	acceptPath := "/api/h2h/challenges/" + c.ID + "/accept"
	accept := func() string {
		return h2hRequest[struct {
			MatchID string `json:"matchId"`
		}](t, mux, "POST", acceptPath, nil, bobCookie, 200).MatchID
	}
	id := accept()
	if id == "" || accept() != id {
		t.Fatal("unranked retry changed match")
	}
	var queued int
	if err := a.db.QueryRow(`SELECT count(*) FROM h2h_queue`).Scan(&queued); err != nil || queued != 0 {
		t.Fatalf("challenge left a Pro wait behind: %d %v", queued, err)
	}
	if _, err := a.db.Exec(`UPDATE h2h_matches SET deadline=clock_timestamp()-interval '1 second' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	v := h2hRequest[h2hMatchView](t, mux, "GET", "/api/h2h/matches/"+id, nil, aliceCookie, 200)
	if v.Ranked || v.Mode != headtohead.Standard || v.Status != "settled" || v.Result == nil || v.Result.ScoreBefore != nil || v.Result.ScoreAfter != nil {
		t.Fatalf("unranked settlement: %+v", v)
	}
	var count int
	if err := a.db.QueryRow(`SELECT count(*) FROM h2h_rating_events`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("unranked rating events: %d %v", count, err)
	}
	if after := h2hRequest[testLeaderboard](t, mux, "GET", leaderboardURL, nil, nil, 200); !reflect.DeepEqual(before, after) {
		t.Fatalf("unranked settlement changed leaderboard: before %+v, after %+v", before, after)
	}
	rankedTestTrophies(t, mux, aliceCookie)
	rankedTestTrophies(t, mux, bobCookie)
	for _, handle := range []string{alice.Handle, bob.Handle} {
		w := accountRequest(mux, "GET", "/api/h2h/profiles/"+handle, nil, nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"score":1000,"tier":2,"league":"Rookie League"`) {
			t.Fatalf("unranked game changed standings: %d %s", w.Code, w.Body)
		}
	}
}

func TestH2HPostgresSettlementRollsBackOnRatingFailure(t *testing.T) {
	for _, mode := range []string{"standard", "pro"} {
		t.Run(mode, func(t *testing.T) { testH2HSettlementRollback(t, mode) })
	}
}

func testH2HSettlementRollback(t *testing.T, mode string) {
	t.Helper()
	a, mux, _ := h2hTestSetup(t, accountTestDSN(t))
	_, one := h2hAccount(t, mux)
	_, two := h2hAccount(t, mux)
	h2hRequest[headtohead.QueueStatus](t, mux, "POST", h2hQueuePath+"?mode="+mode, nil, one, 200)
	q := h2hRequest[headtohead.QueueStatus](t, mux, "POST", h2hQueuePath+"?mode="+mode, nil, two, 200)
	path := "/api/h2h/matches/" + q.MatchID
	// Reject updates for seat one, after seat zero's rating/event have been written.
	p := httptest.NewRequest("GET", "https://game.example", nil)
	p.AddCookie(two)
	id, ok := a.current(p)
	if !ok {
		t.Fatal("missing seat one account")
	}
	if _, err := a.db.Exec(`CREATE TABLE test_h2h_rating_failure(player_id text PRIMARY KEY);
 CREATE FUNCTION test_h2h_reject_rating() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN IF EXISTS (SELECT 1 FROM test_h2h_rating_failure f WHERE f.player_id=NEW.id)
 THEN RAISE EXCEPTION 'injected rating update failure'; END IF; RETURN NEW; END $$;
 CREATE TRIGGER test_h2h_reject_rating BEFORE UPDATE OF score,pro_score ON players FOR EACH ROW EXECUTE FUNCTION test_h2h_reject_rating()`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(`INSERT INTO test_h2h_rating_failure VALUES($1)`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(`UPDATE h2h_matches SET deadline=clock_timestamp()-interval '1 second' WHERE id=$1`, q.MatchID); err != nil {
		t.Fatal(err)
	}
	h2hRequest[any](t, mux, "GET", path, nil, one, 503)
	var events, changed, active int
	var settled bool
	if err := a.db.QueryRow(`SELECT (SELECT count(*) FROM h2h_rating_events),
 (SELECT count(*) FROM players WHERE score<>1000 OR wins<>0 OR losses<>0 OR pro_score<>1000 OR pro_wins<>0 OR pro_losses<>0),
 (SELECT count(*) FROM h2h_members WHERE active),
 (SELECT settled_at IS NOT NULL FROM h2h_matches WHERE id=$1)`, q.MatchID).Scan(&events, &changed, &active, &settled); err != nil {
		t.Fatal(err)
	}
	if events != 0 || changed != 0 || active != 2 || settled {
		t.Fatalf("partial settlement: events=%d changed=%d active=%d settled=%v", events, changed, active, settled)
	}
	if _, err := a.db.Exec(`DROP TRIGGER test_h2h_reject_rating ON players`); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			w := accountRequest(mux, "GET", path, nil, two)
			if w.Code != 200 {
				t.Errorf("settlement retry: %d %s", w.Code, w.Body)
			}
		})
	}
	wg.Wait()
	if err := a.db.QueryRow(`SELECT count(*) FROM h2h_rating_events WHERE match_id=$1`, q.MatchID).Scan(&events); err != nil || events != 2 {
		t.Fatalf("rating events after retry: %d %v", events, err)
	}
}

func TestH2HPostgresRejectsUnversionedSchema(t *testing.T) {
	a, _ := accountTestOpen(t, accountTestDSN(t))
	gameFixture(t)
	index, err := catalog.Load("", os.Getenv("CATALOG_SEED_PATH"), os.Getenv("CATALOG_SEED_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	// A preexisting table that lacks required constraints must not be silently
	// accepted by CREATE TABLE IF NOT EXISTS.
	if _, err := a.db.Exec(`CREATE TABLE h2h_queue(player_id text, joined_at timestamptz)`); err != nil {
		t.Fatal(err)
	}
	if _, err := newH2H(t.Context(), a, index); err == nil {
		t.Fatal("opened an unverified H2H schema")
	}
}

func TestProArenaPublicQueueUsesProMatchmaking(t *testing.T) {
	_, mux, _ := h2hTestSetupWith(t, accountTestDSN(t), func(api *h2hAPI) { api.allowLegacyQueue = false })
	_, alice := h2hAccount(t, mux)
	_, bob := h2hAccount(t, mux)
	h2hRequest[any](t, mux, "POST", h2hQueuePath+"?mode=standard", nil, alice, http.StatusGone)
	first := h2hRequest[headtohead.QueueStatus](t, mux, "POST", h2hQueuePath, nil, alice, http.StatusOK)
	if first.Status != "waiting" || first.Mode != headtohead.Pro {
		t.Fatalf("default live queue: %+v", first)
	}
	second := h2hRequest[headtohead.QueueStatus](t, mux, "POST", h2hQueuePath+"?mode=pro", nil, bob, http.StatusOK)
	if second.Status != "matched" || second.MatchID == "" || second.Mode != headtohead.Pro {
		t.Fatalf("Pro Arena pair: %+v", second)
	}
	view := h2hRequest[h2hMatchView](t, mux, "GET", "/api/h2h/matches/"+second.MatchID, nil, alice, http.StatusOK)
	if !view.Ranked || view.Mode != headtohead.Pro || view.Draft.EligibleSlots == nil || len(view.Draft.Choices) != 0 {
		t.Fatalf("not a ranked blind draft: %+v", view)
	}
}

func TestRetiredStandardMatchmakingDoesNotAdmit(t *testing.T) {
	api := &h2hAPI{}
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		w := httptest.NewRecorder()
		api.queue(w, httptest.NewRequest(method, h2hQueuePath+"?mode=standard", nil), "fixture")
		if w.Code != http.StatusGone || !strings.Contains(w.Body.String(), "use_quickplay") {
			t.Fatalf("%s: got %d %s", method, w.Code, w.Body.String())
		}
	}
}

func TestH2HUnavailable(t *testing.T) {
	mux := http.NewServeMux()
	registerH2H(mux, nil)
	for _, r := range []*http.Request{
		httptest.NewRequest("POST", "/api/h2h/queue", nil),
		httptest.NewRequest("GET", "/api/h2h/matches/x", nil),
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 503 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unconfigured H2H returned %d: %s", w.Code, w.Body.String())
		}
	}
}
