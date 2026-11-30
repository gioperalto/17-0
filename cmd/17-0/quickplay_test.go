package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/gioperalto/17-0/internal/headtohead"
)

const quickPlayMatch = "/api/quickplay/match"

type quickPlayResponse struct {
	h2hMatchView
	Token       string `json:"token"`
	WaitSeconds *int   `json:"wait_seconds"`
}

func quickPlaySetup(t *testing.T) (*accountHTTP, http.Handler, http.Handler) {
	t.Helper()
	dsn := accountTestDSN(t)
	a, _, api := h2hTestSetup(t, dsn)
	// Exercise the production mux and independent connection pools against one schema.
	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("ONLINE_PLAY_ENABLED", "true")
	t.Setenv("REDIS_URL", "")
	left, closeLeft := (&application{catalog: api.catalog}).onlineHandler(t.Context())
	t.Cleanup(closeLeft)
	right, closeRight := (&application{catalog: api.catalog}).onlineHandler(t.Context())
	t.Cleanup(closeRight)

	return a, left, right
}

func quickPlayPick(v quickPlayResponse) map[string]any {
	for _, slot := range headtohead.Slots {
		if candidates := v.Draft.Choices[slot]; len(candidates) > 0 {
			return map[string]any{"token": v.Token, "revision": v.Draft.Revision, "slot": slot, "player_id": candidates[len(candidates)-1].ID}
		}
	}
	panic("no legal Quick Play slot")
}

func finishQuickPlay(t *testing.T, mux http.Handler, cookie *http.Cookie, v quickPlayResponse) (quickPlayResponse, map[string]any) {
	t.Helper()
	var cmd map[string]any
	for i := 0; v.Result == nil && i < len(headtohead.Slots); i++ {
		cmd = quickPlayPick(v)
		next := h2hRequest[quickPlayResponse](t, mux, "POST", quickPlayMatch+"/pick", cmd, cookie, 200)
		if next.Token == "" || next.Token == v.Token || next.Draft.Revision != v.Draft.Revision+1 || next.ID != v.ID {
			t.Fatalf("pick did not advance exactly once: %+v", next)
		}
		for _, slot := range next.Draft.Roster {
			if slot.Slot == cmd["slot"] && (slot.Pick == nil || slot.Pick.Player.ID != cmd["player_id"]) {
				t.Fatalf("explicit choice not committed: %+v", slot)
			}
		}
		v = next
	}
	if v.Result == nil || v.Status != "settled" || len(v.Result.OpponentRoster) != len(headtohead.Slots) || v.Result.ScoreBefore != nil || v.Result.ScoreAfter != nil {
		t.Fatalf("invalid unranked settlement: %+v", v)
	}
	return v, cmd
}

func TestQuickPlayStatusDoesNotRecreateAbandonedDraft(t *testing.T) {
	a, left, right := quickPlaySetup(t)
	_, cookie := h2hAccount(t, left)
	match := h2hRequest[quickPlayResponse](t, left, "GET", quickPlayMatch, nil, cookie, 200)
	found := h2hRequest[quickPlayResponse](t, right, "GET", quickPlayMatch+"/status", nil, cookie, 200)
	if found.ID != match.ID || found.Token != match.Token {
		t.Fatal("status did not return current draft")
	}
	if w := accountRequest(left, "POST", quickPlayMatch+"/abandon", map[string]string{"token": match.Token}, cookie); w.Code != 204 {
		t.Fatalf("abandon: %d", w.Code)
	}
	h2hRequest[any](t, right, "POST", quickPlayMatch+"/pick", quickPlayPick(match), cookie, 409)
	idle := h2hRequest[quickPlayResponse](t, right, "GET", quickPlayMatch+"/status", nil, cookie, 200)
	if idle.Status != "idle" || idle.ID != "" || idle.Token != "" {
		t.Fatal("status resurrected a draft")
	}
	var rows int
	if err := a.db.QueryRow("SELECT count(*) FROM quickplay_drafts").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("after status: draft rows=%d err=%v", rows, err)
	}
}

func TestQuickPlayPostgresInstantAndRecent(t *testing.T) {
	a, left, right := quickPlaySetup(t)
	_, one := h2hAccount(t, left)
	_, two := h2hAccount(t, left)
	h2hRequest[map[string]string](t, left, "GET", quickPlayMatch, nil, nil, 401)
	first := h2hRequest[quickPlayResponse](t, left, "GET", quickPlayMatch, nil, one, 200)
	if first.Status != "drafting" || first.Mode != "quickplay" || first.Ranked || !first.OpponentReady || first.WaitSeconds == nil || *first.WaitSeconds != 0 || first.Opponent != "House roster" || first.Token == "" || first.Result != nil {
		t.Fatalf("invalid instant response: %+v", first)
	}
	raw := h2hRequest[map[string]json.RawMessage](t, right, "GET", quickPlayMatch, nil, one, 200)
	if raw["deadline"] != nil || raw["result"] != nil || string(raw["token"]) != `"`+first.Token+`"` {
		t.Fatalf("draft not resumed privately: %v", raw)
	}
	h2hRequest[map[string]string](t, right, "POST", quickPlayMatch+"/pick", quickPlayPick(first), two, 409)
	done, cmd := finishQuickPlay(t, left, one, first)
	replay := h2hRequest[quickPlayResponse](t, right, "POST", quickPlayMatch+"/pick", cmd, one, 200)
	if replay.Token != done.Token || replay.Result == nil || replay.Result.Winner != done.Result.Winner {
		t.Fatalf("settlement replay changed the result: %+v", replay)
	}
	own := h2hRequest[quickPlayResponse](t, right, "GET", quickPlayMatch, nil, one, 200)
	other := h2hRequest[quickPlayResponse](t, right, "GET", quickPlayMatch, nil, two, 200)
	if own.Opponent != "House roster" || own.ID == first.ID || other.Opponent != "Saved roster" || other.Result != nil {
		t.Fatalf("incorrect recent opponent selection: own=%s other=%s", own.Opponent, other.Opponent)
	}
	h2hRequest[map[string]string](t, right, "POST", quickPlayMatch+"/pick", cmd, one, 409)
	for table, want := range map[string]int{"recent_rosters": 1, "h2h_matches": 0, "h2h_queue": 0, "h2h_rating_events": 0} {
		var count int
		if err := a.db.QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil || count != want {
			t.Fatalf("%s: count=%d want=%d err=%v", table, count, want, err)
		}
	}
	otherDone, _ := finishQuickPlay(t, right, two, other)
	if otherDone.Result.OpponentFranchise != done.Draft.Franchise || !reflect.DeepEqual(otherDone.Result.OpponentRoster, done.Draft.Roster) {
		t.Fatal("settlement did not face the first account's saved roster")
	}
	board := h2hRequest[testLeaderboard](t, right, "GET", leaderboardURL+"?mode=quickplay", nil, nil, 200)
	if len(board.Entries) != 2 {
		t.Fatalf("expected one standings row for each initiating account: %+v", board)
	}
	for _, row := range board.Entries {
		if row.Wins+row.Losses != 1 {
			t.Fatalf("saved roster owner received a result for someone else's game: %+v", row)
		}
	}
}

func TestQuickPlayPostgresRerollSharesTokenAndRevision(t *testing.T) {
	_, left, right := quickPlaySetup(t)
	_, cookie := h2hAccount(t, left)
	v := h2hRequest[quickPlayResponse](t, left, "GET", quickPlayMatch, nil, cookie, 200)
	reroll := map[string]any{"token": v.Token, "revision": 0, "control": "franchise_team"}
	next := h2hRequest[quickPlayResponse](t, left, "POST", quickPlayMatch+"/reroll", reroll, cookie, 200)
	if next.Token == v.Token || next.Draft.Revision != 1 || next.Draft.Franchise == v.Draft.Franchise || !next.Draft.Rerolls["franchise_team"] {
		t.Fatalf("reroll not committed: %+v", next)
	}
	h2hRequest[map[string]string](t, right, "POST", quickPlayMatch+"/pick", quickPlayPick(v), cookie, 409)
	picked := h2hRequest[quickPlayResponse](t, right, "POST", quickPlayMatch+"/pick", quickPlayPick(next), cookie, 200)
	replay := h2hRequest[quickPlayResponse](t, left, "POST", quickPlayMatch+"/reroll", reroll, cookie, 200)
	if replay.Token != picked.Token || replay.Draft.Revision != 2 {
		t.Fatalf("reroll retry did not return current committed draft: %+v", replay)
	}
}

func TestQuickPlayPostgresConcurrentFinalPick(t *testing.T) {
	a, left, right := quickPlaySetup(t)
	player, cookie := h2hAccount(t, left)
	profilePath := "/api/h2h/profiles/" + player.Handle
	type standing struct {
		Wins, Losses int
		Rank         *int
		Score        *int
		League       *string
	}
	profile := func() *standing {
		return h2hRequest[struct{ QuickPlay *standing }](t, right, "GET", profilePath, nil, nil, 200).QuickPlay
	}
	if q := profile(); q == nil || q.Rank != nil || q.Wins != 0 || q.Losses != 0 || q.Score != nil || q.League != nil {
		t.Fatalf("unplayed Quick Play profile: %+v", q)
	}
	v := h2hRequest[quickPlayResponse](t, left, "GET", quickPlayMatch, nil, cookie, 200)
	for i := 0; i < len(headtohead.Slots)-1; i++ {
		v = h2hRequest[quickPlayResponse](t, left, "POST", quickPlayMatch+"/pick", quickPlayPick(v), cookie, 200)
	}
	cmd := quickPlayPick(v)
	var wg sync.WaitGroup
	// Fail the draft write after the recent-roster insert; neither can commit.
	if _, err := a.db.Exec(`ALTER TABLE quickplay_drafts ADD CONSTRAINT test_unsettled CHECK (state->'Game'->'Outcome' = 'null'::jsonb)`); err != nil {
		t.Fatal(err)
	}
	h2hRequest[map[string]string](t, left, "POST", quickPlayMatch+"/pick", cmd, cookie, 503)
	var n int
	if err := a.db.QueryRow(`SELECT count(*) FROM recent_rosters`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("settlement insert survived rollback: %d (%v)", n, err)
	}
	resumed := h2hRequest[quickPlayResponse](t, right, "GET", quickPlayMatch, nil, cookie, 200)
	if resumed.Token != v.Token || resumed.Result != nil {
		t.Fatal("failed settlement advanced draft")
	}
	if q := profile(); q.Wins+q.Losses != 0 || q.Rank != nil {
		t.Fatalf("failed settlement advanced standings: %+v", q)
	}
	rankedTestTrophies(t, right, cookie)
	if _, err := a.db.Exec(`ALTER TABLE quickplay_drafts DROP CONSTRAINT test_unsettled`); err != nil {
		t.Fatal(err)
	}
	responses := make([]*quickPlayResponse, 2)
	for i, mux := range []http.Handler{left, right} {
		wg.Go(func() {
			w := accountRequest(mux, "POST", quickPlayMatch+"/pick", cmd, cookie)
			var v quickPlayResponse
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
				t.Errorf("final pick %d: %d %s", i, w.Code, w.Body.String())
				return
			}
			responses[i] = &v
		})
	}
	wg.Wait()
	if responses[0] == nil || responses[1] == nil || responses[0].Token != responses[1].Token || responses[0].Result == nil || responses[1].Result == nil {
		t.Fatal("concurrent retry did not observe one committed settlement")
	}
	if err := a.db.QueryRow(`SELECT count(*) FROM recent_rosters`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("recent roster count: %d (%v)", n, err)
	}
	q := profile()
	if q.Wins+q.Losses != 1 || q.Rank == nil || *q.Rank != 1 || (q.Wins == 1) != (responses[0].Result.Winner == "You") || q.Score != nil || q.League != nil {
		t.Fatalf("settled Quick Play standing: %+v, result: %+v", q, responses[0].Result)
	}
	before := rankedTestTrophies(t, right, cookie, "quickplay-first")
	finishQuickPlay(t, right, cookie, h2hRequest[quickPlayResponse](t, right, "GET", quickPlayMatch, nil, cookie, 200))
	if q := profile(); q.Wins+q.Losses != 2 || q.Rank == nil || *q.Rank != 1 {
		t.Fatalf("second game did not add exactly one result: %+v", q)
	}
	if after := rankedTestTrophies(t, left, cookie, "quickplay-first"); !reflect.DeepEqual(before, after) {
		t.Fatal("remaining #1 rewrote the original trophy")
	}
}

func TestQuickPlayPostgresAbandon(t *testing.T) {
	a, left, right := quickPlaySetup(t)
	_, cookie := h2hAccount(t, left)
	v := h2hRequest[quickPlayResponse](t, left, "GET", quickPlayMatch, nil, cookie, 200)
	cmd := quickPlayPick(v)
	picked := h2hRequest[quickPlayResponse](t, right, "POST", quickPlayMatch+"/pick", cmd, cookie, 200)
	path := quickPlayMatch + "/abandon"
	body := map[string]string{"token": picked.Token}
	r := httptest.NewRequest("POST", "https://game.example"+path, strings.NewReader(`{"token":"`+picked.Token+`"}`))
	r.Header.Set("Origin", "https://other.example")
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(cookie)
	w := httptest.NewRecorder()
	left.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("cross-origin abandon: %d %s", w.Code, w.Body.String())
	}
	h2hRequest[map[string]string](t, left, "POST", path, map[string]string{"token": v.Token}, cookie, 409)
	for _, mux := range []http.Handler{left, right} {
		w := accountRequest(mux, "POST", path, body, cookie)
		if w.Code != 204 || w.Header().Get("Cache-Control") != "no-store" || w.Body.Len() != 0 {
			t.Fatalf("abandon: %d %s", w.Code, w.Body.String())
		}
	}
	h2hRequest[map[string]string](t, right, "POST", quickPlayMatch+"/pick", cmd, cookie, 409)
	fresh := h2hRequest[quickPlayResponse](t, right, "GET", quickPlayMatch, nil, cookie, 200)
	if fresh.ID == picked.ID || fresh.Draft.Revision != 0 {
		t.Fatalf("abandoned draft still active: %+v", fresh)
	}
	h2hRequest[map[string]string](t, left, "POST", path, body, cookie, 409)
	var recent int
	if err := a.db.QueryRow(`SELECT count(*) FROM recent_rosters`).Scan(&recent); err != nil || recent != 0 {
		t.Fatalf("abandoned roster saved: %d (%v)", recent, err)
	}
}

func TestQuickPlayPostgresConcurrentRetention(t *testing.T) {
	a, left, right := quickPlaySetup(t)
	_, one := h2hAccount(t, left)
	_, two := h2hAccount(t, left)
	_, three := h2hAccount(t, left)
	_, oldCmd := finishQuickPlay(t, left, one, h2hRequest[quickPlayResponse](t, left, "GET", quickPlayMatch, nil, one, 200))
	// Bring the bounded pool to capacity without drafting 99 identical fixtures.
	if _, err := a.db.Exec(`INSERT INTO recent_rosters(player_id,roster) SELECT player_id,roster FROM recent_rosters CROSS JOIN generate_series(1,99)`); err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{two, three}
	muxes := []http.Handler{left, right}
	var cmds [2]map[string]any
	for i, cookie := range cookies {
		v := h2hRequest[quickPlayResponse](t, muxes[i], "GET", quickPlayMatch, nil, cookie, 200)
		if v.Opponent != "Saved roster" {
			t.Fatal(v.Opponent)
		}
		for range len(headtohead.Slots) - 1 {
			v = h2hRequest[quickPlayResponse](t, muxes[i], "POST", quickPlayMatch+"/pick", quickPlayPick(v), cookie, 200)
		}
		cmds[i] = quickPlayPick(v)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, cookie := range cookies {
		wg.Go(func() {
			<-start
			w := accountRequest(muxes[i], "POST", quickPlayMatch+"/pick", cmds[i], cookie)
			if w.Code != 200 {
				t.Errorf("final pick %d: %d %s", i, w.Code, w.Body.String())
			}
		})
	}
	close(start)
	wg.Wait()
	// The first settlement still replays, but its evicted roster never returns.
	h2hRequest[quickPlayResponse](t, right, "POST", quickPlayMatch+"/pick", oldCmd, one, 200)
	var count, oldest, newest int
	if err := a.db.QueryRow(`SELECT count(*), min(id), max(id) FROM recent_rosters`).Scan(&count, &oldest, &newest); err != nil || count != 100 || oldest != 3 || newest != 102 {
		t.Fatalf("retention: count=%d oldest=%d newest=%d (%v)", count, oldest, newest, err)
	}
}
