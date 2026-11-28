package main

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
)

const leadershipContextPin = "53ec715c53bbf5cfe62746ce30f0c502e742eb96217623282efae665a8f22c35"

func TestHistoricalLeadershipDisclosure(t *testing.T) {
	gameFixture(t)
	path, err := filepath.Abs("../../release/season-context.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SEASON_CONTEXT_PATH", path)
	t.Setenv("SEASON_CONTEXT_SHA256", leadershipContextPin)
	contexts, err := catalog.LoadSeasonContext(path, leadershipContextPin, []catalog.TeamKey{{Season: 2002, Franchise: "BUF"}})
	if err != nil {
		t.Fatal(err)
	}
	// Production startup without a season model must still show leadership.
	srv := httptest.NewServer(startupHandler())
	defer srv.Close()

	for _, mode := range []string{"standard", "pro"} {
		t.Run(mode, func(t *testing.T) {
			check := func(v map[string]json.RawMessage, raw string, complete bool) {
				t.Helper()
				if (string(v["complete"]) == "true") != complete || v["results"] != nil || v["franchise_ratings"] != nil {
					t.Fatal("unexpected completion, simulation results, or unmodeled score")
				}
				var pair gamePair
				if err := json.Unmarshal(v["franchise"], &pair); err != nil {
					t.Fatal(err)
				}
				row, ok := contexts.Lookup(catalog.TeamKey{Season: pair.Season, Franchise: pair.Franchise})
				if !ok {
					t.Fatalf("test did not find franchise %+v", pair)
				}
				payload, _, _ := strings.Cut(gameToken(t, v), ".")
				decoded, err := tokenEncoding.DecodeString(payload)
				if err != nil || strings.Contains(string(decoded), "leadership") || strings.Contains(string(decoded), row.Leadership.Owners[0].Name) {
					t.Fatal("leadership must stay out of the continuation token")
				}
				if mode == "pro" && !complete {
					if v["leadership"] != nil || strings.Contains(raw, row.Leadership.Owners[0].Name) || strings.Contains(raw, row.Leadership.Coaches[0].Name) {
						t.Fatal("Pro disclosed leadership before the seventh pick")
					}
					return
				}
				var got catalog.LeadershipSummary
				if err := json.Unmarshal(v["leadership"], &got); err != nil {
					t.Fatalf("missing leadership for %+v: %v", pair, err)
				}
				if !reflect.DeepEqual(got, row.Leadership) {
					t.Fatalf("leadership did not match the current franchise %+v: %+v", pair, got)
				}
			}
			v, raw := postGame(t, srv.URL, "start", map[string]string{"mode": mode}, 200)
			check(v, raw, false)
			for _, control := range []string{"franchise_team", "franchise_year", "player_team", "player_year"} {
				before := string(v["leadership"])
				v, raw = postGame(t, srv.URL, "reroll", action(v, "control", control), 200)
				check(v, raw, false)
				if mode == "standard" && strings.HasPrefix(control, "player_") && before != string(v["leadership"]) {
					t.Fatal("player reroll changed franchise leadership")
				}
			}
			for i, slot := range gameSlots {
				v, raw = postGame(t, srv.URL, "pick", action(v, "slot", slot.name), 200)
				check(v, raw, i == len(gameSlots)-1)
			}
		})
	}
}
