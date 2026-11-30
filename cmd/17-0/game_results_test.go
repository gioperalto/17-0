package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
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
					intro, record, ok := strings.Cut(result.Recap, "\n\n")
					if !ok || !strings.Contains(intro, "One Sunday") || !strings.HasPrefix(record, "You finished 16–1.") {
						t.Fatalf("missing grade S opener before record: %q", result.Recap)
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

func TestSeasonRecapOpeningForEveryGrade(t *testing.T) {
	seen := make(map[string]string)
	for wins := 0; wins <= simulation.Games; wins++ {
		grade, _ := resultGrade(wins)
		season := simulation.Season{Wins: wins, Losses: simulation.Games - wins}
		if wins < simulation.Games {
			season.FirstLoss = 1
		}
		opening, rest, ok := strings.Cut(seasonRecap(grade, season, nil), "\n\n")
		if !ok || opening == "" || rest != simulation.Recap(season, nil) {
			t.Fatalf("grade %s: missing distinct opening before the factual recap", grade)
		}
		if prev, exists := seen[opening]; exists && prev != grade {
			t.Fatalf("grades %s and %s share an opening", prev, grade)
		}
		if grade == "S+" && (!strings.Contains(opening, "’72 Dolphins") || !strings.Contains(opening, "17-game")) {
			t.Fatalf("perfect-season opening lost its historical nod: %q", opening)
		}
		seen[opening] = grade
	}
	if len(seen) != 7 {
		t.Fatalf("expected seven distinct grade openings, got %d", len(seen))
	}
}

func TestSeasonTimelineDoesNotExposeInjuryCounterfactual(t *testing.T) {
	var season simulation.Season
	season.Games[0].Absent = []string{"qb", "te"}
	season.Games[0].CostWin = []string{"qb"}
	body, err := json.Marshal(seasonTimeline(season, map[string]string{"qb": "Casey", "te": "Taylor"})[0])
	if err != nil || !strings.Contains(string(body), `"injuries":[{"player":"Casey"},{"player":"Taylor"}]`) {
		t.Fatalf("expected both injuries without outcome hints: %s (%v)", body, err)
	}
	// A tab running the old renderer interprets a missing decisive flag as false.
	// It must not see names-only data in the field it uses for counterfactuals.
	var legacy struct {
		Absences []json.RawMessage `json:"absences"`
	}
	if err := json.Unmarshal(body, &legacy); err != nil || len(legacy.Absences) != 0 || strings.Contains(string(body), `"decisive"`) {
		t.Fatalf("legacy renderer could show a false claim: %s (%v)", body, err)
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
