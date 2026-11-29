package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/headtohead"
)

func TestH2HPostgresRankedModeQueues(t *testing.T) {
	_, mux, _ := h2hTestSetup(t, accountTestDSN(t))
	_, alice := h2hAccount(t, mux)
	_, bob := h2hAccount(t, mux)
	_, charlie := h2hAccount(t, mux)
	queue := func(method, query string, cookie *http.Cookie, want, mode string) string {
		t.Helper()
		q := h2hRequest[headtohead.QueueStatus](t, mux, method, h2hQueuePath+query, nil, cookie, 200)
		if q.Status != want || string(q.Mode) != mode {
			t.Fatalf("%s %s = %+v; want %s/%s", method, query, q, want, mode)
		}
		return q.MatchID
	}
	for _, method := range []string{"GET", "POST", "PUT", "DELETE"} {
		h2hRequest[any](t, mux, method, h2hQueuePath+"?mode=invalid", nil, alice, 400)
	}
	queue("POST", "", alice, "waiting", "standard")
	queue("POST", "?mode=pro", bob, "waiting", "pro")
	queue("PUT", "?mode=pro", alice, "idle", "pro")
	queue("DELETE", "?mode=pro", alice, "idle", "pro")
	queue("GET", "", alice, "waiting", "standard")
	id := queue("POST", "?mode=pro", alice, "matched", "pro")
	if id == "" || queue("POST", "", alice, "matched", "pro") != id || queue("GET", "?mode=pro", bob, "matched", "pro") != id {
		t.Fatal("cross-mode request did not resume the same active match")
	}
	queue("POST", "", charlie, "waiting", "standard")
}

func TestH2HPostgresProDraftIsBlindAfterRestart(t *testing.T) {
	dsn := accountTestDSN(t)
	a, mux, api := h2hTestSetup(t, dsn)
	_, alice := h2hAccount(t, mux)
	_, bob := h2hAccount(t, mux)
	queue := h2hQueuePath + "?mode=pro"
	h2hRequest[any](t, mux, "POST", queue, nil, alice, 200)
	q := h2hRequest[headtohead.QueueStatus](t, mux, "POST", queue, nil, bob, 200)
	path := "/api/h2h/matches/" + q.MatchID
	type wireView struct {
		Mode   headtohead.Mode `json:"mode"`
		Ranked bool            `json:"ranked"`
		Draft  struct {
			h2hDraftView
			Eligible []string `json:"eligible_slots"`
		} `json:"draft"`
	}
	view := h2hRequest[wireView](t, mux, "GET", path, nil, alice, 200)
	if view.Mode != headtohead.Pro || !view.Ranked || len(view.Draft.Choices) != 0 || view.Draft.Draw == nil || !slices.Equal(view.Draft.Eligible, headtohead.Slots[:]) {
		t.Fatalf("unexpected Pro view: %+v", view)
	}
	var best string
	for _, draw := range api.catalog.Keys() {
		if pair(draw) == *view.Draft.Draw {
			best = api.catalog.Candidates(draw, "QB")[0].ID
			break
		}
	}
	if best == "" {
		t.Fatal("fixture missing a QB for the current draw")
	}
	a.close()
	_, mux, _ = h2hTestSetup(t, dsn)
	for _, id := range []string{best, "unknown-id"} {
		res := h2hRequest[map[string]string](t, mux, "POST", path+"/pick", headtohead.Pick{Slot: "QB", PlayerID: id}, alice, 422)
		if res["error"] != "ineligible_pick" {
			t.Fatal(res)
		}
	}
	pick := headtohead.Pick{Slot: "QB"}
	for range 2 {
		v := h2hRequest[wireView](t, mux, "POST", path+"/pick", pick, alice, 200)
		if v.Draft.Revision != 1 || v.Draft.Roster[0].Pick == nil || v.Draft.Roster[0].Pick.Player.ID != best || len(v.Draft.Choices) != 0 || !slices.Equal(v.Draft.Eligible, headtohead.Slots[1:]) {
			t.Fatalf("Pro slot auto-pick: %+v", v.Draft)
		}
	}
}

func TestH2HPostgresProMatchmakingAndSettlementUseProStandings(t *testing.T) {
	a, mux, api := h2hTestSetup(t, accountTestDSN(t))
	alice, ac := h2hAccount(t, mux)
	bob, bc := h2hAccount(t, mux)
	charlie, cc := h2hAccount(t, mux)
	// Alice arrives first and has Charlie's Standard score, but Bob's Pro
	// score is in Charlie's league. Do not let Alice and Bob match on setup.
	if _, err := a.db.Exec(`UPDATE players SET score=1300, pro_score=300 WHERE handle=$1`, alice.Handle); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(`UPDATE players SET score=300, pro_score=1400 WHERE handle=$1`, bob.Handle); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(`UPDATE players SET score=1300, pro_score=1400 WHERE handle=$1`, charlie.Handle); err != nil {
		t.Fatal(err)
	}
	queue := h2hQueuePath + "?mode=pro"
	h2hRequest[any](t, mux, "POST", queue, nil, ac, 200)
	// Insert the second live waiter without triggering a match between the
	// two candidates; the normal HTTP claim then picks among both waiters.
	if _, err := a.db.Exec(`INSERT INTO h2h_queue(player_id,mode,expires_at) SELECT id,'pro',clock_timestamp()+interval '30 seconds' FROM players WHERE handle=$1`, bob.Handle); err != nil {
		t.Fatal(err)
	}
	q := h2hRequest[headtohead.QueueStatus](t, mux, "POST", queue, nil, cc, 200)
	path := "/api/h2h/matches/" + q.MatchID
	if v := h2hRequest[h2hMatchView](t, mux, "GET", path, nil, cc, 200); v.Opponent != bob.Handle {
		t.Fatalf("matched against %s instead of Pro league peer %s", v.Opponent, bob.Handle)
	}
	if _, err := a.db.Exec(`UPDATE h2h_matches SET deadline=clock_timestamp() WHERE id=$1`, q.MatchID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := api.store.AdvanceExpired(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []struct {
		handle   string
		cookie   *http.Cookie
		standard int
	}{{bob.Handle, bc, 300}, {charlie.Handle, cc, 1300}} {
		v := h2hRequest[h2hMatchView](t, mux, "GET", path, nil, p.cookie, 200)
		if v.Result == nil || v.Result.ScoreBefore == nil || *v.Result.ScoreBefore != 1400 || v.Result.ScoreAfter == nil {
			t.Fatalf("missing Pro settlement: %+v", v.Result)
		}
		if v.Draft.EligibleSlots == nil || *v.Draft.EligibleSlots == nil || len(*v.Draft.EligibleSlots) != 0 {
			t.Fatal("completed Pro draft must return an empty eligible_slots array")
		}
		if v.Result.Winner == p.handle {
			rankedTestTrophies(t, mux, p.cookie, "h2h-first", "h2h-top-ten")
		} else {
			rankedTestTrophies(t, mux, p.cookie, "h2h-top-ten")
		}
		var score, wins, losses, proScore, proWins, proLosses, events int
		if err := a.db.QueryRow(`SELECT score,wins,losses,pro_score,pro_wins,pro_losses,
 (SELECT count(*) FROM h2h_rating_events WHERE match_id=$2 AND player_id=p.id AND score_before=1400 AND score_after=$3)
 FROM players p WHERE handle=$1`, p.handle, q.MatchID, *v.Result.ScoreAfter).Scan(&score, &wins, &losses, &proScore, &proWins, &proLosses, &events); err != nil {
			t.Fatal(err)
		}
		if score != p.standard || wins != 0 || losses != 0 || proScore != *v.Result.ScoreAfter || proWins+proLosses != 1 || (proWins == 1) != (v.Result.Winner == p.handle) || events != 1 {
			t.Fatalf("incorrect standings for %s: Standard %d/%d/%d Pro %d/%d/%d events %d", p.handle, score, wins, losses, proScore, proWins, proLosses, events)
		}
	}
	if q := h2hRequest[headtohead.QueueStatus](t, mux, "GET", h2hQueuePath, nil, bc, 200); q.Status != "idle" {
		t.Fatalf("Pro history surfaced in Standard: %+v", q)
	}
	if status := h2hRequest[headtohead.QueueStatus](t, mux, "GET", queue, nil, bc, 200); status.Status != "settled" || status.MatchID != q.MatchID {
		t.Fatalf("Pro history missing: %+v", status)
	}
}

func TestH2HProEligibleSlotsExcludeUnfilledSlotWithoutCandidate(t *testing.T) {
	gameFixture(t)
	raw, err := os.ReadFile(os.Getenv("CATALOG_SEED_PATH"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture catalog.Catalog
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	team := fixture.Teams[0]
	// A player listed at a different role in another season can only be
	// drafted once. The current draw's only QB has already been selected at RB.
	prior := fixture.Teams[2]
	prior.Roles["RB"][0].ID = team.Roles["QB"][0].ID
	if prior.Roles["QB"][0].ID == team.Roles["QB"][0].ID {
		prior.Roles["QB"][0].ID += "-replacement"
	}
	raw, err = json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "sparse.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	index, err := catalog.Load("", path, fmt.Sprintf("%x", sha256.Sum256(raw)))
	if err != nil {
		t.Fatal(err)
	}
	draw := catalog.TeamKey{Franchise: team.Franchise, Season: team.Season}
	d := draft.State{Franchise: draw, Draw: draw}
	d.Roster[draft.RB] = draft.Selection{Draw: catalog.TeamKey{Franchise: prior.Franchise, Season: prior.Season}, ID: prior.Roles["RB"][0].ID}
	view := (&h2hAPI{catalog: index}).view(headtohead.View{Mode: headtohead.Pro, Draft: d}).Draft
	if view.EligibleSlots == nil || !slices.Equal(*view.EligibleSlots, []string{"WR1", "WR2", "TE", "D/ST", "K"}) || len(view.Choices) != 0 {
		t.Fatalf("Pro eligibility includes filled RB or unavailable QB, or exposed choices: %+v", view)
	}
}

func TestH2HPostgresUpgradeVersionTwoPreservesStandardPlay(t *testing.T) {
	dsn := accountTestDSN(t)
	a, mux, _ := h2hTestSetup(t, dsn)
	alice, ac := h2hAccount(t, mux)
	_, bc := h2hAccount(t, mux)
	_, cc := h2hAccount(t, mux)
	if _, err := a.db.Exec(`UPDATE players SET score=1200,wins=4,losses=2 WHERE handle=$1`, alice.Handle); err != nil {
		t.Fatal(err)
	}
	h2hRequest[any](t, mux, "POST", h2hQueuePath, nil, ac, 200)
	q := h2hRequest[headtohead.QueueStatus](t, mux, "POST", h2hQueuePath, nil, bc, 200)
	h2hRequest[any](t, mux, "POST", h2hQueuePath, nil, cc, 200)
	path := "/api/h2h/matches/" + q.MatchID
	picked := h2hRequest[h2hMatchView](t, mux, "POST", path+"/pick", headtohead.Pick{Slot: "QB"}, ac, 200)
	// Restore the populated database to its v2 shape before reopening it.
	if _, err := a.db.Exec(`ALTER TABLE h2h_queue DROP COLUMN mode;
 ALTER TABLE h2h_matches DROP COLUMN mode;
 ALTER TABLE players DROP COLUMN pro_score,DROP COLUMN pro_wins,DROP COLUMN pro_losses;
 DELETE FROM h2h_schema_version WHERE version=3;`); err != nil {
		t.Fatal(err)
	}
	a.close()
	a, mux, _ = h2hTestSetup(t, dsn)
	if got := h2hRequest[headtohead.QueueStatus](t, mux, "GET", h2hQueuePath, nil, cc, 200); got.Mode != headtohead.Standard || got.Status != "waiting" {
		t.Fatalf("legacy wait did not survive: %+v", got)
	}
	resumed := h2hRequest[h2hMatchView](t, mux, "GET", path, nil, ac, 200)
	if resumed.Mode != headtohead.Standard || resumed.Draft.Revision != 1 || resumed.Draft.Roster[0].Pick == nil || resumed.Draft.Roster[0].Pick.Player.ID != picked.Draft.Roster[0].Pick.Player.ID || len(resumed.Draft.Choices) == 0 {
		t.Fatalf("legacy draft did not survive: %+v", resumed)
	}
	var standard, pro [3]int
	if err := a.db.QueryRow(`SELECT score,wins,losses,pro_score,pro_wins,pro_losses FROM players WHERE handle=$1`, alice.Handle).Scan(&standard[0], &standard[1], &standard[2], &pro[0], &pro[1], &pro[2]); err != nil {
		t.Fatal(err)
	}
	if standard != [3]int{1200, 4, 2} || pro != [3]int{1000, 0, 0} {
		t.Fatalf("migration changed legacy standings or Pro defaults: %v %v", standard, pro)
	}
}
