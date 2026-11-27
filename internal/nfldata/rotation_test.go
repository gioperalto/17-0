package nfldata

import (
	"os"
	"strings"
	"testing"
)

func TestReadRotationsRejectsIncompleteSeason(t *testing.T) {
	const data = "game_id,season,game_type,home_team,away_team,home_score,away_score,div_game\n" +
		"example,2023,REG,BUF,MIA,14,7,1\n"
	if got, err := ReadRotations(strings.NewReader(data), 2023, 2023); got != nil || err == nil || !strings.Contains(err.Error(), "requires 32 franchises") {
		t.Fatalf("incomplete season returned %v, %v", got, err)
	}
}

func TestReadRotationsRejectsInvalidScores(t *testing.T) {
	const header = "game_id,season,game_type,home_team,away_team,home_score,away_score,div_game\n"
	for _, tc := range []struct{ scores, field string }{
		{"not-a-score,7", "home_score"},
		{"14,-1", "away_score"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			data := header + "example,2023,REG,BUF,MIA," + tc.scores + ",1\n"
			got, err := ReadRotations(strings.NewReader(data), 2023, 2023)
			if got != nil || err == nil || !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("invalid score returned %v, %v", got, err)
			}
		})
	}
}

func TestHistoricalRotations(t *testing.T) {
	path := os.Getenv("NFLDATA_ROTATION_AUDIT")
	if path == "" {
		t.Skip("set NFLDATA_ROTATION_AUDIT to the audited games.csv")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	all, err := ReadRotations(f, 2002, 2025)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 24 {
		t.Fatalf("got %d seasons", len(all))
	}
	for year, teams := range all {
		if len(teams) != 32 {
			t.Fatalf("%d: %d teams", year, len(teams))
		}
	}
	for _, tc := range []struct {
		team string
		want [4]string
	}{
		{"BUF", [4]string{"BAL", "CIN", "CLE", "PIT"}}, {"CIN", [4]string{"BUF", "MIA", "NE", "NYJ"}},
	} {
		r := all[2022][tc.team]
		if !r.InferredSameConference || r.SameConference != tc.want {
			t.Fatalf("%s: %+v", tc.team, r)
		}
	}
	inferred := 0
	for _, teams := range all {
		for _, r := range teams {
			if r.InferredSameConference {
				inferred++
			}
		}
	}
	if inferred != 2 {
		t.Fatalf("inferred %d teams, want 2", inferred)
	}
}
