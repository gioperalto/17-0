package nfldata

import (
	"strings"
	"testing"
)

func TestKickerDistanceEvidence(t *testing.T) {
	for _, x := range []struct {
		list        string
		count       int
		known, fail bool
	}{
		{"37;62", 2, true, false}, {"", 0, true, false}, {"", 1, false, false}, {"NA", 1, false, false}, {"37;NA", 2, false, false}, {"37", 2, false, true}, {"-1", 1, false, true}, {"x", 1, false, true},
	} {
		got, err := kickDistances(x.list, x.count)
		if (err != nil) != x.fail || (err == nil && got.Complete != x.known) {
			t.Errorf("%+v: %+v %v", x, got, err)
		}
	}
}

func TestKickerAttempts(t *testing.T) {
	s, err := ReadSchedule(strings.NewReader("game_id,season,game_type,week,away_team,away_score,home_team,home_score\na,2000,REG,1,SD,0,OAK,9\n"))
	if err != nil {
		t.Fatal(err)
	}
	header := strings.ReplaceAll(kickerColumns, " ", ",") + "\n"
	base := "a,2000,REG,1,LAC,OAK,p,K,Kicker,"
	valid := base + "3,1,1,1,54,NA,37,1,0,0,1\n"
	lines, err := s.ReadKickers(strings.NewReader(header + valid))
	if err != nil {
		t.Fatal(err)
	}
	line := lines[StintKey{"p", 2000, "LAC"}][0]
	if line.FieldGoals.Blocked != 1 || line.MadeDistances.Yards[0] != 54 || line.MissedDistances.Complete || line.ExtraPoints.Blocked != 1 {
		t.Fatalf("%+v", line)
	}
	for _, input := range []string{base + "2,1,1,1,54,45,37,1,0,0,1\n", base + ",1,1,1,54,45,37,1,0,0,1\n", valid + valid} {
		if _, err := s.ReadKickers(strings.NewReader(header + input)); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}
