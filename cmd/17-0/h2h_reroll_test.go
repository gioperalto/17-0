package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/headtohead"
)

func h2hRerollTestSetup(t *testing.T, dsn string) (*accountHTTP, *http.ServeMux, *h2hAPI) {
	t.Helper()
	return h2hTestSetupWith(t, dsn, func(api *h2hAPI) { api.rerollsEnabled = true })
}

func TestH2HPostgresRerolls(t *testing.T) {
	dsn := accountTestDSN(t)
	a, mux, _ := h2hRerollTestSetup(t, dsn)
	_, one := h2hAccount(t, mux)
	_, two := h2hAccount(t, mux)
	_, visitor := h2hAccount(t, mux)
	h2hRequest[headtohead.QueueStatus](t, mux, "POST", h2hQueuePath, nil, one, 200)
	q := h2hRequest[headtohead.QueueStatus](t, mux, "POST", h2hQueuePath, nil, two, 200)
	path := "/api/h2h/matches/" + q.MatchID
	get := func(c *http.Cookie) h2hMatchView {
		return h2hRequest[h2hMatchView](t, mux, "GET", path, nil, c, 200)
	}
	post := func(c *http.Cookie, revision int, control string) h2hMatchView {
		return h2hRequest[h2hMatchView](t, mux, "POST", path+"/reroll", map[string]any{"revision": revision, "control": control}, c, 200)
	}
	refuse := func(c *http.Cookie, revision int, control string, status int, code string) {
		t.Helper()
		out := h2hRequest[map[string]string](t, mux, "POST", path+"/reroll", map[string]any{"revision": revision, "control": control}, c, status)
		if out["error"] != code {
			t.Fatalf("reroll refusal = %v, want %s", out, code)
		}
	}
	type budgetView struct {
		Draft struct {
			Used   map[string]bool `json:"rerolls_used"`
			Locked *bool           `json:"franchise_locked"`
		} `json:"draft"`
	}
	budget := func(want map[string]bool, locked bool) {
		t.Helper()
		got := h2hRequest[budgetView](t, mux, "GET", path, nil, one, 200)
		if !reflect.DeepEqual(got.Draft.Used, want) || got.Draft.Locked == nil || *got.Draft.Locked != locked {
			t.Fatalf("reroll metadata = %+v, want %v / locked=%v", got.Draft, want, locked)
		}
	}
	start, opponent := get(one), get(two)
	refuse(nil, 0, "franchise_team", 401, "authentication_required")
	refuse(visitor, 0, "franchise_team", 404, "match_not_found")
	refuse(one, 0, "bogus", 400, "invalid_control")
	refuse(one, 1, "franchise_team", 409, "draft_revision_conflict")
	missing := h2hRequest[map[string]string](t, mux, "POST", path+"/reroll", map[string]string{"control": "franchise_team"}, one, 400)
	if missing["error"] != "invalid_reroll" {
		t.Fatal(missing)
	}
	cross := httptest.NewRequest("POST", "https://game.example"+path+"/reroll", nil)
	cross.Header.Set("Origin", "https://other.example")
	cross.AddCookie(one)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, cross)
	if w.Code != 403 {
		t.Fatalf("cross-origin reroll: %d %s", w.Code, w.Body)
	}
	used := map[string]bool{"franchise_team": false, "franchise_year": false, "player_team": false, "player_year": false}
	budget(used, false)

	team := post(one, 0, "franchise_team")
	if team.Draft.Franchise.Franchise == start.Draft.Franchise.Franchise || team.Draft.Franchise.Season != start.Draft.Franchise.Season || *team.Draft.Draw != *start.Draft.Draw || team.Draft.Revision != 1 || !team.Deadline.Equal(start.Deadline) {
		t.Fatalf("franchise team reroll changed the wrong state: before=%+v after=%+v", start, team)
	}
	used["franchise_team"] = true
	budget(used, false)
	year := post(one, 1, "franchise_year")
	if year.Draft.Franchise.Season == team.Draft.Franchise.Season || year.Draft.Franchise.Franchise != team.Draft.Franchise.Franchise || *year.Draft.Draw != *team.Draft.Draw || year.Draft.Revision != 2 {
		t.Fatalf("franchise year reroll changed the wrong state: before=%+v after=%+v", team, year)
	}
	used["franchise_year"] = true
	refuse(one, 2, "franchise_team", 409, "reroll_used")
	refuse(one, 0, "player_team", 409, "draft_revision_conflict")
	h2hRequest[any](t, mux, "POST", path+"/pick", headtohead.Pick{Revision: 1, Slot: "QB"}, one, 409)

	pick := headtohead.Pick{Revision: 2, Slot: "QB"}
	picked := h2hRequest[h2hMatchView](t, mux, "POST", path+"/pick", pick, one, 200)
	if picked.Draft.Revision != 3 || picked.Draft.Roster[0].Pick == nil {
		t.Fatalf("pick did not advance the shared revision: %+v", picked.Draft)
	}
	budget(used, true)
	refuse(one, 3, "franchise_team", 409, "franchise_locked")
	playerTeam := post(one, 3, "player_team")
	if playerTeam.Draft.Draw.Franchise == picked.Draft.Draw.Franchise || playerTeam.Draft.Draw.Season != picked.Draft.Draw.Season || playerTeam.Draft.Franchise != picked.Draft.Franchise || !reflect.DeepEqual(playerTeam.Draft.Roster, picked.Draft.Roster) || playerTeam.Draft.Revision != 4 {
		t.Fatalf("player team reroll changed the wrong state: before=%+v after=%+v", picked, playerTeam)
	}
	used["player_team"] = true
	playerYear := post(one, 4, "player_year")
	if playerYear.Draft.Draw.Season == playerTeam.Draft.Draw.Season || playerYear.Draft.Draw.Franchise != playerTeam.Draft.Draw.Franchise || playerYear.Draft.Franchise != picked.Draft.Franchise || !reflect.DeepEqual(playerYear.Draft.Roster, picked.Draft.Roster) || playerYear.Draft.Revision != 5 {
		t.Fatalf("player year reroll changed the wrong state: before=%+v after=%+v", playerTeam, playerYear)
	}
	used["player_year"] = true
	refuse(one, 5, "player_year", 409, "reroll_used")
	a.close()
	_, mux, _ = h2hRerollTestSetup(t, dsn)
	budget(used, true)
	if got := post(one, 0, "franchise_team"); !reflect.DeepEqual(got, playerYear) {
		t.Fatal("reroll retry after restart did not return the current draft")
	}
	if got := h2hRequest[h2hMatchView](t, mux, "POST", path+"/pick", pick, one, 200); !reflect.DeepEqual(got, playerYear) {
		t.Fatal("pick retry after a reroll did not return the current draft")
	}
	if got := get(two); !reflect.DeepEqual(got, opponent) {
		t.Fatal("one seat's actions changed the opponent's view")
	}
	if got := post(two, 0, "franchise_team"); got.Draft.Revision != 1 {
		t.Fatal("opponent cannot spend their own reroll")
	}
	current := playerYear
	for current.Draft.Draw != nil {
		var slot string
		for _, s := range current.Draft.Roster {
			if len(current.Draft.Choices[s.Slot]) > 0 {
				slot = s.Slot
				break
			}
		}
		current = h2hRequest[h2hMatchView](t, mux, "POST", path+"/pick", headtohead.Pick{Revision: current.Draft.Revision, Slot: slot}, one, 200)
	}
	refuse(one, current.Draft.Revision, "player_team", 409, "draft_complete")
	if got := get(one); !reflect.DeepEqual(got, current) {
		t.Fatal("completed seat changed while waiting for opponent")
	}
}

type oneSeasonCatalog struct{ *catalog.Index }

func (c oneSeasonCatalog) Keys() []catalog.TeamKey {
	var keys []catalog.TeamKey
	for _, k := range c.Index.Keys() {
		if k.Season == 2002 {
			keys = append(keys, k)
		}
	}
	return keys
}

func TestH2HPostgresRerollWithoutAlternativeDoesNotSpendBudget(t *testing.T) {
	a, mux, api := h2hRerollTestSetup(t, accountTestDSN(t))
	store, err := headtohead.Open(t.Context(), a.db, oneSeasonCatalog{api.catalog})
	if err != nil {
		t.Fatal(err)
	}
	api.store = store
	_, one := h2hAccount(t, mux)
	_, two := h2hAccount(t, mux)
	h2hRequest[any](t, mux, "POST", h2hQueuePath, nil, one, 200)
	q := h2hRequest[headtohead.QueueStatus](t, mux, "POST", h2hQueuePath, nil, two, 200)
	path := "/api/h2h/matches/" + q.MatchID
	before := h2hRequest[h2hMatchView](t, mux, "GET", path, nil, one, 200)
	for _, control := range []string{"franchise_year", "player_year"} {
		got := h2hRequest[map[string]string](t, mux, "POST", path+"/reroll", map[string]any{"revision": 0, "control": control}, one, 409)
		if got["error"] != "no_reroll_alternative" {
			t.Fatal(got)
		}
	}
	if after := h2hRequest[h2hMatchView](t, mux, "GET", path, nil, one, 200); !reflect.DeepEqual(after, before) {
		t.Fatal("unavailable alternatives changed persisted draft state")
	}
}

func TestH2HPostgresRerollsRacePickAndRespectDeadline(t *testing.T) {
	dsn := accountTestDSN(t)
	a, left, _ := h2hRerollTestSetup(t, dsn)
	_, right, _ := h2hRerollTestSetup(t, dsn)
	_, one := h2hAccount(t, left)
	_, two := h2hAccount(t, left)
	queue := h2hQueuePath + "?mode=pro"
	h2hRequest[any](t, left, "POST", queue, nil, one, 200)
	q := h2hRequest[headtohead.QueueStatus](t, left, "POST", queue, nil, two, 200)
	path := "/api/h2h/matches/" + q.MatchID
	get := func() h2hMatchView {
		return h2hRequest[h2hMatchView](t, left, "GET", path, nil, one, 200)
	}
	first := headtohead.Pick{Slot: "QB"}
	picked := h2hRequest[h2hMatchView](t, left, "POST", path+"/pick", first, one, 200)
	// Emulate a v1 match persisted before the reroll history field existed.
	if _, err := a.db.Exec(`UPDATE h2h_matches SET state=state-'Rerolls' WHERE id=$1`, q.MatchID); err != nil {
		t.Fatal(err)
	}
	if retry := h2hRequest[h2hMatchView](t, right, "POST", path+"/pick", first, one, 200); !reflect.DeepEqual(retry, picked) {
		t.Fatal("legacy pick replay returned a different match")
	}
	reroll := map[string]any{"revision": 1, "control": "player_team"}
	var pickResponse, rerollResponse *httptest.ResponseRecorder
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Go(func() {
		<-start
		pickResponse = accountRequest(left, "POST", path+"/pick", headtohead.Pick{Revision: 1, Slot: "RB"}, one)
	})
	wg.Go(func() {
		<-start
		rerollResponse = accountRequest(right, "POST", path+"/reroll", reroll, one)
	})
	close(start)
	wg.Wait()
	winner, loser := pickResponse, rerollResponse
	if rerollResponse.Code == 200 {
		winner, loser = rerollResponse, pickResponse
	}
	if winner.Code != 200 || loser.Code != 409 {
		t.Fatalf("expected one committed action: pick=%d %s, reroll=%d %s", pickResponse.Code, pickResponse.Body, rerollResponse.Code, rerollResponse.Body)
	}
	var refusal map[string]string
	if err := json.Unmarshal(loser.Body.Bytes(), &refusal); err != nil || refusal["error"] != "draft_revision_conflict" {
		t.Fatalf("race loser did not report revision conflict: %s", loser.Body)
	}
	current := get()
	if current.Draft.Revision != 2 || current.Draft.Rerolls["player_team"] != (rerollResponse.Code == 200) || (current.Draft.Roster[1].Pick != nil) != (pickResponse.Code == 200) {
		t.Fatalf("unexpected committed race state: %+v", current.Draft)
	}
	if pickResponse.Code == 200 {
		reroll["revision"] = 2
		current = h2hRequest[h2hMatchView](t, right, "POST", path+"/reroll", reroll, one, 200)
	}
	if current.Mode != headtohead.Pro || len(current.Draft.Choices) != 0 || current.Draft.EligibleSlots == nil || len(*current.Draft.EligibleSlots) == 0 || !current.Draft.Rerolls["player_team"] {
		t.Fatalf("Pro reroll did not return a blind draft: %+v", current.Draft)
	}
	if _, err := a.db.Exec(`UPDATE h2h_matches SET deadline=clock_timestamp()-interval '1 second' WHERE id=$1`, q.MatchID); err != nil {
		t.Fatal(err)
	}
	late := h2hRequest[h2hMatchView](t, right, "POST", path+"/reroll", map[string]any{"revision": current.Draft.Revision, "control": "player_year"}, one, 200)
	if late.Status != "settled" || late.Result == nil || late.Draft.Revision != current.Draft.Revision || !reflect.DeepEqual(late.Draft.Rerolls, current.Draft.Rerolls) || !reflect.DeepEqual(late.Draft.Roster[0], picked.Draft.Roster[0]) || !reflect.DeepEqual(late, get()) {
		t.Fatalf("late reroll mutated the draft or failed to settle: %+v", late)
	}
}
