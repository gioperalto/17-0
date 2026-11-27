package catalog

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/gioperalto/17-0/internal/nfldata"
)

func TestSummarizeLeadershipPreservesChangesAndUnassignedGames(t *testing.T) {
	owner := nfldata.LeadTerm{Leader: nfldata.Leader{Name: "An Ownership Group", Title: "Controlling Owner", Source: "https://example.org/owner"}}
	gm := nfldata.LeadTerm{Leader: nfldata.Leader{Name: "A Personnel Lead", Title: "Director of Football Operations", Source: "https://example.org/gm"}}
	games := []nfldata.LeadershipGame{
		{TeamGame: nfldata.TeamGame{Week: 1}, Owner: owner, Personnel: gm, Coach: "Head Coach"},
		{TeamGame: nfldata.TeamGame{Week: 2}, Owner: owner, Coach: "Acting Coach", InterimSource: "https://example.org/interim"},
		{TeamGame: nfldata.TeamGame{Week: 4}, Owner: owner, Coach: "Acting Coach", InterimSource: "https://example.org/interim"},
		{TeamGame: nfldata.TeamGame{Week: 5}, Owner: owner, Personnel: gm, Coach: "Head Coach"},
	}
	got := SummarizeLeadership(nfldata.FranchiseLeadership{Played: games})
	want := LeadershipSummary{
		Owners: []LeadershipStint{{Name: owner.Name, Title: owner.Title, Source: owner.Source, FirstWeek: 1, LastWeek: 5, Games: 4}},
		Personnel: []LeadershipStint{
			{Name: gm.Name, Title: gm.Title, Source: gm.Source, FirstWeek: 1, LastWeek: 1, Games: 1},
			{FirstWeek: 2, LastWeek: 4, Games: 2},
			{Name: gm.Name, Title: gm.Title, Source: gm.Source, FirstWeek: 5, LastWeek: 5, Games: 1},
		},
		Coaches: []LeadershipStint{
			{Name: "Head Coach", FirstWeek: 1, LastWeek: 1, Games: 1},
			{Name: "Acting Coach", Source: "https://example.org/interim", Interim: true, FirstWeek: 2, LastWeek: 4, Games: 2},
			{Name: "Head Coach", FirstWeek: 5, LastWeek: 5, Games: 1},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestHistoricalLeadershipProjection(t *testing.T) {
	path := os.Getenv("LEADERSHIP_GAMES_CSV")
	if path == "" {
		t.Skip("set LEADERSHIP_GAMES_CSV to the pinned games.csv")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != "5cf67472d410197feacffa390a1c694f1a8e410305be02d4f6a2e13b117750b8" {
		t.Fatalf("schedule SHA-256 changed: %s", got)
	}
	idx, err := nfldata.ReadHistoricalLeadership(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	const teams = "ARI ATL BAL BUF CAR CHI CIN CLE DAL DEN DET GB HOU IND JAX KC LA LAC LV MIA MIN NE NO NYG NYJ PHI PIT SEA SF TB TEN WAS"
	var seasons, gaps int
	for year := 2002; year <= 2025; year++ {
		for _, team := range strings.Fields(teams) {
			franchise, ok := idx.Lookup(year, team)
			if !ok {
				t.Fatalf("missing franchise %d %s", year, team)
			}
			seasons++
			summary := SummarizeLeadership(franchise)
			for _, role := range [][]LeadershipStint{summary.Owners, summary.Coaches, summary.Personnel} {
				var count, last int
				for _, stint := range role {
					if stint.FirstWeek <= last || stint.LastWeek < stint.FirstWeek || stint.Games < 1 || stint.Games > stint.LastWeek-stint.FirstWeek+1 {
						t.Fatalf("%d %s: invalid stint %+v", year, team, stint)
					}
					last = stint.LastWeek
					count += stint.Games
				}
				if count != franchise.Games {
					t.Fatalf("%d %s: projected %d games, want %d", year, team, count, franchise.Games)
				}
			}
			for _, stint := range summary.Personnel {
				if stint.Name == "" {
					gaps += stint.Games
				}
			}
		}
	}
	if seasons != 768 || gaps != 7332 {
		t.Fatalf("audited %d franchise-seasons and %d unassigned personnel game sides", seasons, gaps)
	}
	t.Logf("verified %d compact leadership summaries; preserved %d unassigned personnel game sides", seasons, gaps)
}
