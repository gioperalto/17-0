package catalog

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gioperalto/17-0/internal/nfldata"
)

func TestJoinOpponentMarginsRejectsMissingEvidence(t *testing.T) {
	schedule, err := nfldata.ReadSchedule(strings.NewReader(`game_id,season,game_type,week,away_team,away_score,home_team,home_score
tie,2022,REG,1,BUF,10,MIA,10
unplayed,2022,REG,2,BUF,NA,CIN,NA
playoff,2022,WC,19,BUF,10,CIN,24
old,2021,REG,1,BUF,9,CIN,12
`))
	if err != nil {
		t.Fatal(err)
	}
	slots := []nfldata.OpponentSlot{{Opponent: "BUF", Venue: "home"}, {Opponent: "CIN"}}
	plan, err := joinOpponentMargins(schedule, 2022, slots[:1])
	if err != nil || len(plan) != 1 || plan[0] != (OpponentContext{"BUF", "home", 0, 1}) {
		t.Fatalf("played tie should supply zero-margin evidence: %v, %v", plan, err)
	}
	plan, err = joinOpponentMargins(schedule, 2022, slots)
	if err == nil || !strings.Contains(err.Error(), "CIN") || plan != nil {
		t.Fatalf("absent same-season regular-season evidence should reject the whole plan: %v, %v", plan, err)
	}
}

func TestHistoricalOpponentContexts(t *testing.T) {
	games := pinnedOpponentInput(t, "NFLDATA_ROTATION_AUDIT", "5cf67472d410197feacffa390a1c694f1a8e410305be02d4f6a2e13b117750b8")
	standings := pinnedOpponentInput(t, "NFLDATA_STANDINGS_AUDIT", "83c32db289bb11de3355475769154bb2d5cf92ebad5be55c466519f198ccb6fa")
	contexts, err := BuildOpponentContexts(bytes.NewReader(games), bytes.NewReader(standings))
	if err != nil {
		t.Fatal(err)
	}
	if len(contexts) != 768 {
		t.Fatalf("got %d franchise-seasons, want 768", len(contexts))
	}
	for year := 2002; year <= 2025; year++ {
		clubs := 0
		for key, plan := range contexts {
			if key.Season != year {
				continue
			}
			clubs++
			if len(plan) != 17 {
				t.Fatalf("%+v: %d slots, want 17", key, len(plan))
			}
			for i, slot := range plan {
				if _, ok := contexts[OpponentContextKey{year, slot.Opponent}]; !ok || slot.Opponent == key.Franchise {
					t.Fatalf("%+v: invalid opponent %q", key, slot.Opponent)
				}
				wantGames := 17
				if year < 2021 || year == 2022 && (slot.Opponent == "BUF" || slot.Opponent == "CIN") {
					wantGames = 16
				}
				if slot.CompletedGames != wantGames {
					t.Fatalf("%+v vs %s: %d completed games, want %d", key, slot.Opponent, slot.CompletedGames, wantGames)
				}
				if i < 6 {
					if i%2 == 0 && slot.Designation != "home" || i%2 == 1 && (slot.Designation != "away" || plan[i-1].Opponent != slot.Opponent) {
						t.Fatalf("%+v: invalid divisional slot %+v", key, slot)
					}
				} else if slot.Designation != "" {
					t.Fatalf("%+v: unexpected designation in %+v", key, slot)
				}
			}
		}
		if clubs != 32 {
			t.Fatalf("%d: %d clubs, want 32", year, clubs)
		}
	}
	for _, check := range []struct {
		key      OpponentContextKey
		opponent string
		margin   int64
		meetings int
	}{
		{OpponentContextKey{2002, "BUF"}, "MIA", 77, 2},
		{OpponentContextKey{2002, "KC"}, "LV", 146, 2},  // OAK in the input
		{OpponentContextKey{2022, "BUF"}, "CIN", 96, 1}, // scheduled in the plan, not a margin observation
		{OpponentContextKey{2022, "CIN"}, "BUF", 169, 1},
		{OpponentContextKey{2025, "BUF"}, "MIA", -77, 2},
	} {
		found := 0
		for _, slot := range contexts[check.key] {
			if slot.Opponent == check.opponent {
				found++
				if slot.PointDifferential != check.margin {
					t.Fatalf("%+v vs %s: margin %d, want %d", check.key, check.opponent, slot.PointDifferential, check.margin)
				}
			}
		}
		if found != check.meetings {
			t.Fatalf("%+v vs %s: %d slots, want %d", check.key, check.opponent, found, check.meetings)
		}
	}
	t.Logf("validated %d plans with 17 slots each, including 2022 BUF–CIN with only 16 observed games per team", len(contexts))
}

func TestHistoricalOpponentContextsRejectIncompleteSeason(t *testing.T) {
	games := pinnedOpponentInput(t, "NFLDATA_ROTATION_AUDIT", "5cf67472d410197feacffa390a1c694f1a8e410305be02d4f6a2e13b117750b8")
	standings := pinnedOpponentInput(t, "NFLDATA_STANDINGS_AUDIT", "83c32db289bb11de3355475769154bb2d5cf92ebad5be55c466519f198ccb6fa")
	prefix := []byte("\n2025_09_KC_BUF,")
	before, tail, found := bytes.Cut(games, prefix)
	_, after, hasNewline := bytes.Cut(tail, []byte("\n"))
	if !found || !hasNewline || bytes.Count(games, prefix) != 1 {
		t.Fatal("expected exactly one complete Kansas City–Buffalo fixture row")
	}
	truncated := bytes.Join([][]byte{before, after}, []byte("\n"))
	plan, err := BuildOpponentContexts(bytes.NewReader(truncated), bytes.NewReader(standings))
	if plan != nil || err == nil || !strings.Contains(err.Error(), "16 completed games, want 17") {
		t.Fatalf("expected incomplete season rejection, got %d plans and error %v", len(plan), err)
	}
}

func pinnedOpponentInput(t *testing.T, env, want string) []byte {
	t.Helper()
	path := os.Getenv(env)
	if path == "" {
		t.Skipf("set %s to the pinned CSV", env)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != want {
		t.Fatalf("%s SHA-256 = %s, want %s", env, got, want)
	}
	return data
}
