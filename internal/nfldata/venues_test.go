package nfldata

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestVenueEvidenceTreatsBothSidesOfNeutralGameAsNeutral(t *testing.T) {
	const input = `game_id,season,game_type,week,away_team,away_score,home_team,home_score,location
neutral,2019,REG,1,OAK,21,CHI,18,Neutral
ordinary,2019,REG,2,CHI,15,OAK,20,Home
cancelled,2019,REG,3,CHI,,OAK,,
playoff,2019,POST,4,OAK,30,CHI,20,Neutral
`
	got, err := ReadVenueEvidence(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id, team, want string
	}{
		{"neutral", "LV", "neutral"}, {"neutral", "CHI", "neutral"},
		{"ordinary", "LV", "home"}, {"ordinary", "CHI", "away"},
		{"cancelled", "CHI", ""}, {"playoff", "CHI", ""}, {"neutral", "BUF", ""},
	} {
		if v := got.Venue(tc.id, tc.team); v != tc.want {
			t.Errorf("%s %s: got %q, want %q", tc.id, tc.team, v, tc.want)
		}
	}
	if _, err := ReadVenueEvidence(strings.NewReader(strings.Replace(input, ",Neutral", ",Unknown", 1))); err == nil {
		t.Error("accepted an unrecognized venue for a played game")
	}
}

func TestHistoricalVenueEvidence(t *testing.T) {
	path := os.Getenv("NFLDATA_ROTATION_AUDIT")
	if path == "" {
		t.Skip("set NFLDATA_ROTATION_AUDIT to the pinned games.csv")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != "5cf67472d410197feacffa390a1c694f1a8e410305be02d4f6a2e13b117750b8" {
		t.Fatalf("schedule SHA-256 changed: %s", got)
	}
	evidence, err := ReadVenueEvidence(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := ReadSchedule(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, games := range schedule.byTeam {
		for _, game := range games {
			if game.Season >= 2002 && game.Season <= 2025 {
				counts[evidence.Venue(game.GameID, game.Team.Franchise)]++
			}
		}
	}
	if len(counts) != 3 || counts["neutral"] != 132 || counts["home"] != 6157 || counts["away"] != 6157 {
		t.Fatalf("venue counts by team-game side: %v", counts)
	}
	t.Logf("venue counts by team-game side: %v", counts)
}
