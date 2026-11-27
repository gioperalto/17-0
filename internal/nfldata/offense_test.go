package nfldata

import (
	"os"
	"strings"
	"testing"
)

func TestOffenseTeamSplit(t *testing.T) {
	s, err := ReadSchedule(strings.NewReader("game_id,season,game_type,week,away_team,away_score,home_team,home_score\na,2000,REG,1,SD,0,OAK,9\nb,2000,REG,2,KC,21,OAK,9\n"))
	if err != nil {
		t.Fatal(err)
	}
	makeRow := func(id, week, team, opp, yds string) string {
		return strings.Join([]string{id, "2000", "REG", week, team, opp, "p1", "WR", "Test Player", "0", "0", "0", "0", "1", "-2", "0", "0", "3", "2", yds, "1", "0", "0", "0", "1"}, ",") + "\n"
	}
	header := strings.ReplaceAll(offenseColumns, " ", ",") + "\n"
	stints, err := s.ReadOffense(strings.NewReader(header + makeRow("b", "2", "KC", "LV", "20") + makeRow("a", "1", "LAC", "OAK", "10")))
	if err != nil {
		t.Fatal(err)
	}
	for tm, yds := range map[string]int{"LAC": 10, "KC": 20} {
		got := stints[StintKey{"p1", 2000, tm}]
		if len(got) != 1 || got[0].ReceivingYards != yds || got[0].RushingYards != -2 || got[0].ReceivingFumblesLost != 1 {
			t.Errorf("%s: %+v", tm, got)
		}
	}
	for _, input := range []string{makeRow("a", "1", "LAC", "KC", "10"), makeRow("a", "1", "LAC", "OAK", ""), makeRow("a", "1", "LAC", "OAK", "10") + makeRow("a", "1", "SD", "LV", "10")} {
		if _, err := s.ReadOffense(strings.NewReader(header + input)); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

func TestOffenseSourceFixture(t *testing.T) {
	g, err := os.Open("testdata/games.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	s, err := ReadSchedule(g)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open("testdata/offense.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	lines, err := s.ReadOffense(f)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int]map[string]bool{2000: {}, 2025: {}}
	for k, stint := range lines {
		for _, line := range stint {
			seen[k.Season][line.Position] = true
		}
	}
	for _, p := range []string{"QB", "RB", "WR", "TE"} {
		for year, ps := range seen {
			if !ps[p] {
				t.Errorf("missing %d %s", year, p)
			}
		}
	}
}
