package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/simulation"
)

func resultsGameFixture(t *testing.T, run func(draft.State, [32]byte) (simulation.Season, error)) string {
	t.Helper()
	gameFixture(t) // sets up the fixture seed
	index, err := catalog.Load("", os.Getenv("CATALOG_SEED_PATH"), os.Getenv("CATALOG_SEED_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	api, err := newGameAPI(index)
	if err != nil {
		t.Fatal(err)
	}
	api.runSeason = run
	mux := http.NewServeMux()
	registerGame(mux, api)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestGameResultsOnlyAfterFinalPick(t *testing.T) {
	host := resultsGameFixture(t, func(state draft.State, seed [32]byte) (simulation.Season, error) {
		if !state.Complete() || seed == ([32]byte{}) {
			t.Error("runner did not receive completed draft and season seed")
		}
		return simulation.Simulate(simulation.OutcomeDraws(seed), nil, func(game int, _ []string) float64 {
			if game == 5 {
				return 0
			}
			return 1
		})
	})
	for _, mode := range []string{"standard", "pro"} {
		t.Run(mode, func(t *testing.T) {
			v, _ := postGame(t, host, "start", map[string]string{"mode": mode}, 200)
			for i, slot := range []string{"QB", "RB", "WR1", "WR2", "TE", "D/ST", "K"} {
				if v["results"] != nil {
					t.Fatal("results before roster completion")
				}
				req := action(v, "slot", slot)
				v, _ = postGame(t, host, "pick", req, 200)
				if i == 6 {
					var result gameResults
					if err := json.Unmarshal(v["results"], &result); err != nil || result.Wins != 16 || result.Losses != 1 || len(result.Timeline) != 17 || result.Timeline[4].Won || len(result.Timeline[4].Absences) != 0 {
						t.Fatalf("unexpected results: %s", v["results"])
					}
					repeat, _ := postGame(t, host, "pick", req, 200)
					if string(repeat["results"]) != string(v["results"]) {
						t.Fatal("retry changed season results")
					}
				}
			}
		})
	}
}

func TestGameResultsFailureKeepsFinalPick(t *testing.T) {
	for _, failure := range []struct {
		name string
		err  error
	}{
		{"runner error", errors.New("missing model context")},
		{"invalid season", nil},
	} {
		t.Run(failure.name, func(t *testing.T) {
			host := resultsGameFixture(t, func(draft.State, [32]byte) (simulation.Season, error) {
				return simulation.Season{}, failure.err
			})
			v, _ := postGame(t, host, "start", map[string]string{"mode": "standard"}, 200)
			for _, slot := range []string{"QB", "RB", "WR1", "WR2", "TE", "D/ST", "K"} {
				v, _ = postGame(t, host, "pick", action(v, "slot", slot), 200)
			}
			if string(v["complete"]) != "true" || string(v["draw"]) != "null" || v["results"] != nil {
				t.Fatal("expected completed draft without results")
			}
			assertGameError(t, host, "pick", action(v, "slot", "K"), 409, "draft_complete")
		})
	}
}
