package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/simulation"
)

func TestGameResultsOnlyAfterFinalPick(t *testing.T) {
	gameFixture(t) // sets up the fixture seed
	index, err := catalog.Load("", os.Getenv("CATALOG_SEED_PATH"), os.Getenv("CATALOG_SEED_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	api, err := newGameAPI(index)
	if err != nil {
		t.Fatal(err)
	}
	api.runSeason = func(state draft.State, seed [32]byte) (simulation.Season, error) {
		if !state.Complete() || seed == ([32]byte{}) {
			t.Error("runner did not receive completed draft and season seed")
		}
		return simulation.Simulate(simulation.OutcomeDraws(seed), nil, func(game int, _ []string) float64 {
			if game == 5 {
				return 0
			}
			return 1
		})
	}
	mux := http.NewServeMux()
	registerGame(mux, api)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	for _, mode := range []string{"standard", "pro"} {
		t.Run(mode, func(t *testing.T) {
			v, _ := postGame(t, srv.URL, "start", map[string]string{"mode": mode}, 200)
			for i, slot := range []string{"QB", "RB", "WR1", "WR2", "TE", "D/ST", "K"} {
				if v["results"] != nil {
					t.Fatal("results before roster completion")
				}
				req := action(v, "slot", slot)
				v, _ = postGame(t, srv.URL, "pick", req, 200)
				if i == 6 {
					const want = `{"wins":16,"losses":1,"recap":"Fictional simulation: finished 16–1. The first loss came in Game 5 after entering 4–0."}`
					if string(v["results"]) != want {
						t.Fatalf("unexpected results: %s", v["results"])
					}
					repeat, _ := postGame(t, srv.URL, "pick", req, 200)
					if string(repeat["results"]) != want {
						t.Fatal("retry changed season results")
					}
				}
			}
		})
	}
}
