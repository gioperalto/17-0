package main

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestPlayableSeasonFromBundledContext(t *testing.T) {
	gameFixture(t)
	path, err := filepath.Abs("../../release/season-context-v2.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SEASON_CONTEXT_PATH", path)
	t.Setenv("SEASON_CONTEXT_SHA256", "a021a594d8b692dd6967d49530e9c19b799d328653f0499272650c9d7da8c97b")
	t.Setenv("SEASON_RESULTS_ENABLED", "true")
	srv := httptest.NewServer(startupHandler())
	defer srv.Close()
	for _, mode := range []string{"standard", "pro"} {
		t.Run(mode, func(t *testing.T) {
			v, _ := postGame(t, srv.URL, "start", map[string]string{"mode": mode}, 200)
			for i, slot := range gameSlots {
				if v["results"] != nil {
					t.Fatalf("results before pick %d", i+1)
				}
				pick := action(v, "slot", slot.name)
				v, _ = postGame(t, srv.URL, "pick", pick, 200)
				if i == len(gameSlots)-1 {
					again, _ := postGame(t, srv.URL, "pick", pick, 200)
					if string(v["results"]) != string(again["results"]) {
						t.Fatal("retry changed the simulated season")
					}
				}
			}
			var result gameResults
			if err := json.Unmarshal(v["results"], &result); err != nil || result.Wins+result.Losses != 17 || result.Recap == "" {
				t.Fatalf("invalid simulated result: %+v, %v", result, err)
			}
			if len(result.Timeline) != 17 {
				t.Fatalf("expected 17 played games, got %d", len(result.Timeline))
			}
			venues := map[string]int{}
			wins, losses := 0, 0
			for i, game := range result.Timeline {
				if game.Won {
					wins++
				} else {
					losses++
				}
				if game.Number != i+1 || game.Opponent == "" || game.Wins != wins || game.Losses != losses {
					t.Fatalf("invalid timeline row: %+v", game)
				}
				venues[game.Venue]++
			}
			if wins != result.Wins || losses != result.Losses || venues["home"] != 8 || venues["away"] != 8 || venues["neutral"] != 1 {
				t.Fatalf("timeline does not match simulated season: %d–%d, %v", wins, losses, venues)
			}
		})
	}
}
