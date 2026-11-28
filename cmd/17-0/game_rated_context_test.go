package main

import (
	"encoding/json"
	"math"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
)

func TestRatedContextStartup(t *testing.T) {
	path, err := filepath.Abs("../../release/season-context-v2.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	const pin = "db42bcf54999f5dc6c4ee53e3b9b68bc38128787c542b1c2dba5deba41f442f2"
	t.Setenv("SEASON_RESULTS_ENABLED", "")
	gameFixture(t)
	t.Setenv("SEASON_CONTEXT_PATH", path)
	t.Setenv("SEASON_CONTEXT_SHA256", pin)
	contexts, err := catalog.LoadSeasonContext(path, pin, []catalog.TeamKey{{Season: 2002, Franchise: "BUF"}})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(startupHandler())
	defer srv.Close()
	for _, mode := range []string{"standard", "pro"} {
		t.Run(mode, func(t *testing.T) {
			check := func(v map[string]json.RawMessage, complete bool) {
				t.Helper()
				if v["results"] != nil {
					t.Fatal("loading ratings must not activate the simulator")
				}
				if mode == "pro" && !complete {
					if v["franchise_ratings"] != nil {
						t.Fatal("Pro received ratings before pick seven")
					}
					return
				}
				var pair gamePair
				if err := json.Unmarshal(v["franchise"], &pair); err != nil {
					t.Fatal(err)
				}
				row, ok := contexts.Lookup(catalog.TeamKey{Season: pair.Season, Franchise: pair.Franchise})
				if !ok || row.RatingInputs == nil {
					t.Fatalf("missing rated context for %+v", pair)
				}
				var got gameFranchiseRatings
				if err := json.Unmarshal(v["franchise_ratings"], &got); err != nil {
					t.Fatalf("ratings missing: %v", err)
				}
				inputs := row.RatingInputs
				if got.Ownership != inputs.Ownership || got.Coaching != inputs.Coaching || got.Talent != 80 ||
					got.OwnershipEstimated != inputs.OwnershipEstimated || got.CoachingEstimated != inputs.CoachingEstimated ||
					math.Abs(got.Overall-draft.FranchiseOverallDisplay((20*inputs.Ownership+35*80+45*inputs.Coaching)/100)) > 1e-9 {
					t.Fatalf("wrong ratings for %+v: %+v", pair, got)
				}
			}
			v, _ := postGame(t, srv.URL, "start", map[string]string{"mode": mode}, 200)
			check(v, false)
			for _, control := range []string{"franchise_year", "player_team"} {
				v, _ = postGame(t, srv.URL, "reroll", action(v, "control", control), 200)
				check(v, false)
			}
			for i, slot := range gameSlots {
				v, _ = postGame(t, srv.URL, "pick", action(v, "slot", slot.name), 200)
				check(v, i == len(gameSlots)-1)
			}
		})
	}
}
