package nfldata

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
)

func TestHistoricalLeadershipProjectionAudit(t *testing.T) {
	path := os.Getenv("LEADERSHIP_GAMES_CSV")
	if path == "" {
		t.Skip("set LEADERSHIP_GAMES_CSV to the pinned games.csv")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const pin = "5cf67472d410197feacffa390a1c694f1a8e410305be02d4f6a2e13b117750b8"
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != pin {
		t.Fatalf("schedule checksum %s; want %s", got, pin)
	}
	idx, err := ReadHistoricalLeadership(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	type coverage struct{ anySeasons, allSeasons, matchedSides, estimatedSeasons int }
	var owners, coaches coverage
	var seasons, sides int
	for year := 2002; year <= 2025; year++ {
		for franchise := range teamNames {
			got, err := idx.ProjectLeadership(year, franchise)
			if err != nil {
				t.Fatal(err)
			}
			played := idx.teams[teamSeason{year, franchise}].Games
			seasons++
			sides += played
			for _, role := range []struct {
				name   string
				result LeadershipRoleProjection
				count  *coverage
			}{{"Ownership", got.Ownership, &owners}, {"Coaching", got.Coaching, &coaches}} {
				r := role.result
				if len(r.Sides) != played || !(0 <= r.Score && r.Score <= 100) {
					t.Fatalf("%s %d %s: %d/%d sides, score %v", franchise, year, role.name, len(r.Sides), played, r.Score)
				}
				var matched int
				estimated := false
				for _, side := range r.Sides {
					if side.PriorGames > 0 {
						matched++
					}
					if side.PriorGames < 16 {
						estimated = true
					}
				}
				if r.Estimated != estimated || (matched == 0 && r.Score != 50) || (year == 2002 && matched != 0) {
					t.Fatalf("%s %d %s: %d matched, estimated %t, score %v", franchise, year, role.name, matched, r.Estimated, r.Score)
				}
				role.count.matchedSides += matched
				if matched > 0 {
					role.count.anySeasons++
				}
				if matched == played {
					role.count.allSeasons++
				}
				if estimated {
					role.count.estimatedSeasons++
				}
			}
		}
	}
	if seasons != 768 || len(idx.teams) != seasons || sides != 12446 {
		t.Fatalf("unexpected schedule totals: %d projected/%d indexed franchise-seasons, %d sides", seasons, len(idx.teams), sides)
	}
	t.Logf("%d franchise-seasons, %d played sides", seasons, sides)
	for _, role := range []struct {
		name string
		c    coverage
	}{{"Ownership", owners}, {"Coaching", coaches}} {
		c := role.c
		t.Logf("%s: %d/%d seasons with any/all matched sides, %d matched sides, %d seasons and %d sides with no prior match, %d estimated seasons", role.name, c.anySeasons, c.allSeasons, c.matchedSides, seasons-c.anySeasons, sides-c.matchedSides, c.estimatedSeasons)
	}

	for _, tc := range []struct {
		season                   int
		team                     string
		coach                    bool
		matchedSides, priorGames int
	}{
		{2003, "PIT", true, 16, 16}, // Exactly 16 prior games is not estimated.
		{2012, "CLE", false, 7, 48}, // Only the outgoing controlling term has history.
		{2013, "CLE", false, 16, 9}, // The incoming term carries over from its nine 2012 sides.
		{2018, "CLE", true, 8, 32},  // Only the pre-interim Hue Jackson stint carries history.
	} {
		p, err := idx.ProjectLeadership(tc.season, tc.team)
		if err != nil {
			t.Fatal(err)
		}
		r := p.Ownership
		if tc.coach {
			r = p.Coaching
		}
		for k, side := range r.Sides {
			want := 0
			if k < tc.matchedSides {
				want = tc.priorGames
			}
			if side.PriorGames != want {
				t.Errorf("%s: got %d prior games, want %d", side.GameID, side.PriorGames, want)
			}
		}
	}
}
