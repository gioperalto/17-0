package nfldata

import (
	"os"
	"testing"
)

func openFixture(t *testing.T, name string) *os.File {
	t.Helper()
	f, err := os.Open("testdata/" + name + ".csv")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestDefenseBoxScores(t *testing.T) {
	s, err := ReadSchedule(openFixture(t, "defense_schedule"))
	if err != nil {
		t.Fatal(err)
	}
	lines, err := s.ReadDefense(openFixture(t, "defense_team"), openFixture(t, "defense_pbp"))
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		id, team                                                        string
		points, sacks, ints, recoveries, safety, def, punt, kick, other int
	}{
		{"2000_01_SD_OAK", "LV", 6, 2, 3, 1, 1, 0, 0, 0, 0},
		{"2000_01_DEN_STL", "DEN", 41, 2, 3, 0, 0, 1, 0, 0, 0},
		{"2000_01_DEN_STL", "LA", 36, 4, 0, 0, 0, 0, 1, 0, 0},
		{"2025_02_NE_MIA", "MIA", 33, 3, 0, 0, 0, 0, 1, 0, 0},
		{"2025_02_NE_MIA", "NE", 27, 5, 1, 0, 0, 0, 0, 1, 0},
		{"2025_02_CLE_BAL", "BAL", 17, 2, 1, 1, 0, 1, 0, 0, 0},
		{"2025_02_SEA_PIT", "SEA", 17, 3, 2, 0, 0, 0, 0, 0, 1},
	} {
		line := lines[GameTeamKey{x.id, x.team}]
		if line.PointsAgainst != x.points || line.Box == nil || line.Touchdowns == nil {
			t.Errorf("%+v: %+v", x, line)
			continue
		}
		b, d := *line.Box, *line.Touchdowns
		if b.Sacks != x.sacks || b.Interceptions != x.ints || b.OpponentFumbleRecoveries != x.recoveries || b.Safeties != x.safety || d.Defense != x.def || d.PuntReturn != x.punt || d.KickoffReturn != x.kick || d.OtherKickPlay != x.other {
			t.Errorf("%+v: box %+v; TD %+v", x, b, d)
		}
	}
	muff := lines[GameTeamKey{"2000_16_DEN_KC", "DEN"}].Touchdowns
	if muff == nil || muff.OtherKickPlay != 1 || muff.PuntReturn != 0 {
		t.Errorf("muffed punt must credit Denver as scorer, not Kansas City as returner: %+v", muff)
	}
	absent := lines[GameTeamKey{"2000_03_SD_KC", "KC"}]
	if absent.PointsAgainst != 10 || absent.Box != nil || absent.Touchdowns != nil {
		t.Errorf("must preserve missing evidence: %+v", absent)
	}
}
