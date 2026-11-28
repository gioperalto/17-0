package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/simulation"
)

func TestInvalidSeasonContextKeepsDraftReady(t *testing.T) {
	gameFixture(t)
	t.Setenv("SEASON_CONTEXT_PATH", "unused-invalid-context")
	t.Setenv("SEASON_CONTEXT_SHA256", "invalid-pin")
	handler := startupHandlerWithSeason(func(_ *catalog.Index, _ *catalog.SeasonContextIndex) seasonRunner {
		t.Fatal("startup supplied an invalid context to the model")
		return nil
	})
	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest("GET", "/healthz", nil))
	if health.Code != 200 || health.Body.String() != "ok\n" {
		t.Fatalf("draft readiness changed: %d %s", health.Code, health.Body.String())
	}
	srv := httptest.NewServer(handler)
	defer srv.Close()
	v, _ := postGame(t, srv.URL, "start", map[string]string{"mode": "standard"}, 200)
	if v["leadership"] != nil || v["franchise_ratings"] != nil || v["results"] != nil || v["previews"] == nil {
		t.Fatal("invalid optional context should omit leadership and ratings and preserve the Standard draft")
	}
}

// This opt-in exercise uses the real historical artifact with test-only odds.
func TestHistoricalPlanReachesFinalPick(t *testing.T) {
	path := os.Getenv("M20_CONTEXT_SMOKE")
	if path == "" {
		t.Skip("set M20_CONTEXT_SMOKE to an offline context artifact")
	}
	const contextPin = "53ec715c53bbf5cfe62746ce30f0c502e742eb96217623282efae665a8f22c35"
	const catalogPin = "22f963da8044478d25789a8a389a83788f023130e8302a51d33a0837b1eaa0eb"
	release, err := catalog.Load("", os.Getenv("M20_DRAFT_SMOKE_SEED"), catalogPin)
	if err != nil {
		t.Fatal(err)
	}
	var keys []catalog.TeamKey
	for _, key := range release.Keys() {
		if key.Season >= draft.FirstSeason {
			keys = append(keys, key)
		}
	}
	if len(keys) != 768 {
		t.Fatalf("expected the pinned release catalog, got %d playable keys", len(keys))
	}
	if _, err := catalog.LoadSeasonContext(path, contextPin, keys); err != nil {
		t.Fatal(err)
	}
	gameFixture(t)
	t.Setenv("SEASON_CONTEXT_PATH", path)
	t.Setenv("SEASON_CONTEXT_SHA256", contextPin)
	srv := httptest.NewServer(startupHandlerWithSeason(func(index *catalog.Index, contexts *catalog.SeasonContextIndex) seasonRunner {
		return func(state draft.State, seed [32]byte) (simulation.Season, error) {
			inputs, err := resolveSeasonInputs(index, contexts, state, seed)
			if err != nil {
				return simulation.Season{}, err
			}
			if inputs.Franchise != state.Franchise {
				t.Errorf("resolved the wrong franchise: %+v", inputs.Franchise)
			}
			for _, slot := range gameSlots {
				pick, resolved := state.Roster[slot.slot], inputs.Roster[slot.slot]
				if resolved.Draw != pick.Draw || resolved.Player.ID != pick.ID || resolved.Player.Rating == nil {
					t.Errorf("did not resolve the locked %s from its original draw", slot.name)
				}
			}
			if len(inputs.Leadership.Owners) == 0 {
				t.Error("missing historical ownership evidence")
			}
			last := 0
			season, err := simulation.Simulate(simulation.OutcomeDraws(seed), nil, func(game int, _ []string) float64 {
				if game != last+1 {
					t.Errorf("games out of order: %d then %d", last, game)
				}
				last = game
				slot := inputs.Games[game-1]
				if slot.Opponent == "" || slot.CompletedGames <= 0 {
					t.Errorf("missing opponent evidence: %+v", slot)
				}
				// Intentionally artificial: exercise context plumbing, not launch balance.
				if slot.Designation == "away" {
					return 0
				}
				return 1
			})
			if last != simulation.Games {
				t.Error("runner did not reach game 17")
			}
			return season, err
		}
	}))
	defer srv.Close()
	host := srv.URL
	for _, mode := range []string{"standard", "pro"} {
		t.Run(mode, func(t *testing.T) {
			v, _ := postGame(t, host, "start", map[string]string{"mode": mode}, 200)
			for _, slot := range []string{"QB", "RB", "WR1", "WR2", "TE", "D/ST", "K"} {
				if v["results"] != nil {
					t.Fatal("premature results")
				}
				v, _ = postGame(t, host, "pick", action(v, "slot", slot), 200)
			}
			var result gameResults
			if err := json.Unmarshal(v["results"], &result); err != nil {
				t.Fatal(err)
			}
			if result.Wins != 14 || result.Losses != 3 || result.Recap == "" {
				t.Fatalf("fixture should lose only three away-designated divisional games: %+v", result)
			}
		})
	}
}
