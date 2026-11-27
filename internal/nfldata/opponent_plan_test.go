package nfldata

import (
	"maps"
	"os"
	"testing"
)

func TestModernOpponentPlanRejectsMissingEvidence(t *testing.T) {
	if _, err := ModernOpponentPlan(2025, "BUF", nil, nil); err == nil {
		t.Fatal("accepted missing rotations and ranks")
	}
}

func TestHistoricalModernOpponentPlans(t *testing.T) {
	g, s := os.Getenv("NFLDATA_ROTATION_AUDIT"), os.Getenv("NFLDATA_STANDINGS_AUDIT")
	if g == "" || s == "" {
		t.Skip("set both real historical CSV inputs")
	}
	f, err := os.Open(g)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rotations, err := ReadRotations(f, 2019, 2025)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	schedule, err := ReadSchedule(f)
	if err != nil {
		t.Fatal(err)
	}
	sf, err := os.Open(s)
	if err != nil {
		t.Fatal(err)
	}
	defer sf.Close()
	standings, err := ReadDivisionStandings(sf, 2020, 2024)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for year := 2021; year <= 2025; year++ {
		for team := range rotations[year] {
			n++
			plan, err := ModernOpponentPlan(year, team, rotations, standings)
			if err != nil {
				t.Fatalf("%d %s: %v", year, team, err)
			}
			counts, actual, home, away := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
			for _, game := range plan {
				counts[game.Opponent]++
				if game.Venue == "home" {
					home[game.Opponent]++
				}
				if game.Venue == "away" {
					away[game.Opponent]++
				}
			}
			for _, game := range schedule.TeamGames(year, team) {
				actual[game.Opponent.Franchise]++
			}
			if year == 2022 && team == "BUF" {
				actual["CIN"]++
			}
			if year == 2022 && team == "CIN" {
				actual["BUF"]++
			}
			if !maps.Equal(counts, actual) {
				t.Fatalf("%d %s mismatch: got %v want %v", year, team, counts, actual)
			}
			if len(home) != 3 || len(away) != 3 {
				t.Fatalf("%d %s incomplete divisional venues", year, team)
			}
			for _, rival := range rotations[year][team].Division {
				if rival != team && (home[rival] != 1 || away[rival] != 1) {
					t.Fatalf("%d %s incorrect venues for %s", year, team, rival)
				}
			}
		}
	}
	if n != 160 {
		t.Fatalf("audited %d plans", n)
	}
	t.Logf("matched all %d modern opponent sets to the source schedule (including the unplayed 2022 BUF–CIN matchup)", n)
}
