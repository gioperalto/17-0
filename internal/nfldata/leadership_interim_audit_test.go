package nfldata

import (
	"fmt"
	"testing"
)

func auditAddedInterims(t *testing.T, idx *LeadershipIndex) {
	t.Helper()
	for _, tc := range []struct {
		season          int
		team, name, raw string
		offset, games   int
	}{
		{2003, "ATL", "Wade Phillips", "Wade Phillips", 13, 3},
		{2004, "MIA", "Jim Bates", "Jim Bates", 9, 7},
		{2004, "CLE", "Terry Robiskie", "Terry Robiskie", 11, 5},
		{2005, "DET", "Dick Jauron", "Dick Jauron", 11, 5},
		{2007, "ATL", "Emmitt Thomas", "Emmitt Thomas", 13, 3},
		{2008, "LAR", "Jim Haslett", "Jim Haslett", 4, 12},
		{2008, "LV", "Tom Cable", "Tom Cable", 4, 12},
		{2008, "SF", "Mike Singletary", "Mike Singletary", 7, 9},
		{2009, "BUF", "Perry Fewell", "Perry Fewell", 9, 7},
		{2010, "DAL", "Jason Garrett", "Jason Garrett", 8, 8},
		{2010, "MIN", "Leslie Frazier", "Leslie Frazier", 10, 6},
		{2010, "DEN", "Eric Studesville", "Eric Studesville", 12, 4},
		{2010, "SF", "Jim Tomsula", "Jim Tomsula", 15, 1},
		{2011, "JAX", "Mel Tucker", "Mel Tucker", 11, 5},
		{2011, "MIA", "Todd Bowles", "Todd Bowles", 13, 3},
		{2011, "KC", "Romeo Crennel", "Romeo Crennel", 13, 3},
		{2013, "HOU", "Wade Phillips", "Wade Phillips", 13, 3},
		{2014, "LV", "Tony Sparano", "Tony Sparano", 4, 12},
		{2015, "MIA", "Dan Campbell", "Joe Philbin", 4, 12},
		{2015, "TEN", "Mike Mularkey", "Ken Whisenhunt", 7, 9},
		{2015, "PHI", "Pat Shurmur", "Pat Shurmur", 15, 1},
		{2016, "LAR", "John Fassel", "Jeff Fisher", 13, 3},
		{2016, "JAX", "Doug Marrone", "Doug Marrone", 14, 2},
		{2016, "BUF", "Anthony Lynn", "Anthony Lynn", 15, 1},
		{2017, "NYG", "Steve Spagnuolo", "Steve Spagnuolo", 12, 4},
		{2019, "WAS", "Bill Callahan", "Bill Callahan", 5, 11},
		{2020, "HOU", "Romeo Crennel", "Romeo Crennel", 4, 12},
		{2020, "ATL", "Raheem Morris", "Raheem Morris", 5, 11},
		{2020, "DET", "Darrell Bevell", "Darrell Bevell", 11, 3},
		{2020, "DET", "Robert Prince", "Darrell Bevell", 14, 1},
		{2020, "DET", "Darrell Bevell", "Darrell Bevell", 15, 1},
		{2021, "LV", "Rich Bisaccia", "Rich Bisaccia", 5, 12},
		{2021, "JAX", "Darrell Bevell", "Darrell Bevell", 13, 4},
		{2022, "CAR", "Steve Wilks", "Steve Wilks", 5, 12},
		{2022, "IND", "Jeff Saturday", "Jeff Saturday", 9, 8},
		{2023, "LV", "Antonio Pierce", "Antonio Pierce", 8, 9},
		{2023, "CAR", "Chris Tabor", "Chris Tabor", 11, 6},
		{2023, "LAC", "Giff Smith", "Giff Smith", 14, 3},
		{2024, "NYJ", "Jeff Ulbrich", "Robert Saleh", 5, 12},
		{2024, "NO", "Darren Rizzi", "Dennis Allen", 9, 8},
		{2024, "CHI", "Thomas Brown", "Matt Eberflus", 12, 5},
		{2012, "NO", "Aaron Kromer", "Aaron Kromer", 0, 6},
		{2012, "NO", "Joe Vitt", "Joe Vitt", 6, 10},
		{2012, "IND", "Bruce Arians", "Chuck Pagano", 3, 12},
		{2013, "HOU", "Wade Phillips", "Gary Kubiak", 8, 1},
	} {
		t.Run(fmt.Sprintf("%s/%d/%d", tc.team, tc.season, tc.offset), func(t *testing.T) {
			l, ok := idx.Lookup(tc.season, tc.team)
			if !ok {
				t.Fatal("missing franchise-season")
			}
			for i, game := range l.Played {
				active := game.Coach == tc.name && game.InterimSource != ""
				inside := i >= tc.offset && i < tc.offset+tc.games
				// Bevell and Phillips had two distinct assignments in these seasons.
				if !inside && (tc.team == "DET" && tc.season == 2020 && tc.name == "Darrell Bevell" || tc.team == "HOU" && tc.season == 2013) {
					continue
				}
				if active != inside || inside && game.ScheduleCoach != tc.raw {
					t.Errorf("%s: coach %q, source %q, raw %q; expected sourced assignment %t and raw %q during stint", game.GameID, game.Coach, game.InterimSource, game.ScheduleCoach, inside, tc.raw)
					break
				}
			}
		})
	}
}
