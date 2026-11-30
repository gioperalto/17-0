package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/simulation"
)

func achievementIDs(awards []achievement) []string {
	ids := make([]string, 0, len(awards))
	for _, award := range awards {
		ids = append(ids, award.ID)
	}
	return ids
}

func TestAchievementResponseStages(t *testing.T) {
	gameFixture(t)
	index, err := catalog.Load("", os.Getenv("CATALOG_SEED_PATH"), os.Getenv("CATALOG_SEED_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	for _, simulate := range []bool{false, true} {
		name := "roster-only"
		if simulate {
			name = "with simulation"
		}
		t.Run(name, func(t *testing.T) {
			api, err := newGameAPI(index)
			if err != nil {
				t.Fatal(err)
			}
			api.engine, err = draft.New(index, func(int) int { return 0 })
			if err != nil {
				t.Fatal(err)
			}
			if simulate {
				api.runSeason = perfectSeason
				api.shareKey, api.shareOrigin = shareKey{1}, "https://example.test"
			}
			mux := http.NewServeMux()
			registerGame(mux, api)
			registerAchievements(mux, api.shareOrigin, api.shareKey)
			server := httptest.NewServer(mux)
			defer server.Close()
			v, _ := postGame(t, server.URL, "start", map[string]string{"mode": "pro"}, 200)
			for _, slot := range gameSlots {
				if v["achievements"] != nil || v["results"] != nil {
					t.Fatal("received awards or results before draft completion")
				}
				v, _ = postGame(t, server.URL, "pick", action(v, "slot", slot.name), 200)
			}
			var awards []achievement
			if err := json.Unmarshal(v["achievements"], &awards); err != nil || !slices.Equal(achievementIDs(awards), []string{"homecoming"}) {
				t.Fatalf("unexpected roster awards: %s", v["achievements"])
			}
			if (awards[0].URL != "") != simulate {
				t.Fatalf("unexpected roster share URL: %q", awards[0].URL)
			}
			if !simulate {
				if v["results"] != nil {
					t.Fatal("received season results without simulation")
				}
				return
			}
			v, _ = postGame(t, server.URL, "results", map[string]json.RawMessage{"token": v["token"]}, 200)
			var result gameResults
			want := []string{"perfect", "sixteen", "first", "pro", "streak", "clean"}
			if err := json.Unmarshal(v["results"], &result); err != nil || !slices.Equal(achievementIDs(result.Achievements), want) {
				t.Fatalf("unexpected season awards: %s", v["results"])
			}
			for _, award := range append(awards, result.Achievements...) {
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, httptest.NewRequest("GET", award.URL, nil))
				if w.Code != 200 {
					t.Fatalf("award %s link returned %d", award.ID, w.Code)
				}
			}
		})
	}
}

func TestAchievementCatalog(t *testing.T) {
	mux := http.NewServeMux()
	registerAchievements(mux, "https://example.test", shareKey{1})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/achievements", nil))
	var got []achievement
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatalf("catalog: %d %s", w.Code, w.Body.String())
	}
	want := []string{
		"perfect", "sixteen", "injured", "homecoming", "winless", "elite", "hospital", "first", "pro", "streak", "road", "clean",
		"h2h-pro", "h2h-elite", "h2h-ten", "h2h-five", "h2h-upset", "h2h-giant", "h2h-first", "h2h-top-ten", "quickplay-first",
	}
	if !slices.Equal(achievementIDs(got), want) {
		t.Fatalf("catalog IDs: %v", achievementIDs(got))
	}
	for _, a := range got {
		if a.Name == "" || a.Criteria == "" || a.Mark == "" || a.URL != "" {
			t.Fatalf("bad catalog entry: %+v", a)
		}
		if strings.Contains(strings.ToLower(a.Criteria), "simulated") {
			t.Fatalf("unexpected wording: %q", a.Criteria)
		}
	}
}

func TestAchievementSharingStartsWithoutSeasonRunner(t *testing.T) {
	gameFixture(t)
	index, err := catalog.Load("", os.Getenv("CATALOG_SEED_PATH"), os.Getenv("CATALOG_SEED_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	mount := t.TempDir()
	t.Setenv("RAILWAY_VOLUME_MOUNT_PATH", mount)
	t.Setenv("PUBLIC_GAME_URL", "https://example.test")
	h := (&application{catalog: index}).handler()
	if _, err := os.Stat(filepath.Join(mount, shareKeyFile)); err != nil {
		t.Fatalf("startup did not load a sharing key: %v", err)
	}
	key, err := loadShareKey(mount, false)
	if err != nil {
		t.Fatal(err)
	}
	awards := signAchievements(key, "https://example.test", earnedAchievements(map[string]bool{"homecoming": true}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", awards[0].URL, nil))
	if w.Code != 200 {
		t.Fatalf("roster share unavailable without runner: %d", w.Code)
	}
}

func TestRosterAchievements(t *testing.T) {
	for _, tc := range []struct {
		name, mode string
		change     func(*draft.State, []gameSlot)
		want       []string
	}{
		{"standard", "standard", nil, []string{"homecoming", "elite", "hospital"}},
		{"pro", "pro", nil, []string{"homecoming", "elite"}},
		{"different year", "standard", func(d *draft.State, _ []gameSlot) { d.Roster[draft.QB].Draw.Season++ }, []string{"elite", "hospital"}},
		{"raw rating threshold", "standard", func(_ *draft.State, roster []gameSlot) { *roster[draft.DST].Pick.Player.Rating = 94.99 }, []string{"homecoming", "hospital"}},
		{"missing risk", "standard", func(_ *draft.State, roster []gameSlot) { roster[draft.K].Pick.Player.InjuryRisk = "" }, []string{"homecoming", "elite"}},
		{"incomplete", "standard", func(d *draft.State, _ []gameSlot) { d.Roster[draft.QB].ID = "" }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			team := catalog.TeamKey{Franchise: "BUF", Season: 2002}
			d := draft.State{Franchise: team}
			roster := make([]gameSlot, len(gameSlots))
			for i, slot := range gameSlots {
				d.Roster[slot.slot] = draft.Selection{Draw: team, ID: slot.name}
				rating, risk := 95.0, "high"
				if slot.slot == draft.DST {
					risk = ""
				}
				roster[i] = gameSlot{Slot: slot.name, Pick: &gamePick{Player: gamePlayer{Rating: &rating, InjuryRisk: risk}}}
			}
			if tc.change != nil {
				tc.change(&d, roster)
			}
			got := rosterAchievements(gameState{Mode: tc.mode, State: d}, roster)
			if !slices.Equal(achievementIDs(got), tc.want) {
				t.Fatalf("got %v; want %v", achievementIDs(got), tc.want)
			}
		})
	}
}

func TestSeasonAchievements(t *testing.T) {
	for _, tc := range []struct {
		name, mode string
		wins       func(int) bool
		changes    func(*simulation.Season)
		want       []string
	}{
		{"perfect", "pro", func(int) bool { return true }, nil, []string{"perfect", "sixteen", "first", "pro", "streak", "road", "clean"}},
		{"last game loss", "standard", func(i int) bool { return i != 16 }, nil, []string{"sixteen", "first", "streak", "road", "clean"}},
		{"early loss and repeated injury", "standard", func(i int) bool { return i != 0 }, func(s *simulation.Season) { s.Games[0].Absent = []string{"a", "b"}; s.Games[1].Absent = []string{"a"} }, []string{"first", "streak"}},
		{"third distinct injury", "standard", func(i int) bool { return i != 0 }, func(s *simulation.Season) {
			s.Games[0].Absent = []string{"a", "b"}
			s.Games[1].Absent = []string{"a", "c"}
		}, []string{"injured", "first", "streak"}},
		{"winless", "standard", func(int) bool { return false }, nil, []string{"winless", "first", "clean"}},
		{"four straight", "standard", func(i int) bool { return i%5 != 4 }, nil, []string{"first", "clean"}},
		{"seven away wins", "standard", func(int) bool { return true }, func(s *simulation.Season) { s.Games[0].Venue = "neutral" }, []string{"perfect", "sixteen", "first", "streak", "clean"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var inputs [simulation.Games]simulation.GameInput
			for i := range inputs {
				if tc.wins(i) {
					inputs[i].WinChance = 1
				}
			}
			s, err := simulation.Replay(inputs)
			if err != nil {
				t.Fatal(err)
			}
			for i := range s.Games {
				s.Games[i].Venue = "home"
				if i < 8 {
					s.Games[i].Venue = "away"
				}
			}
			if tc.changes != nil {
				tc.changes(&s)
			}
			got := seasonAchievements(tc.mode, s)
			if !slices.Equal(achievementIDs(got), tc.want) {
				t.Fatalf("got %v; want %v", achievementIDs(got), tc.want)
			}
		})
	}
}
