package nfldata

import (
	"strings"
	"testing"
)

func TestDefenseWithholdsUnattributableKickReturn(t *testing.T) {
	s, err := ReadSchedule(strings.NewReader("game_id,season,game_type,week,away_team,away_score,home_team,home_score\ng,2012,REG,1,KC,6,TB,0\n"))
	if err != nil {
		t.Fatal(err)
	}
	box := strings.ReplaceAll(defenseColumns, " ", ",") + "\ng,2012,REG,1,KC,TB,0,0,0,0,0,0,0\n"
	pbp := strings.ReplaceAll(playColumns, " ", ",") + "\ng,1,2012,REG,TB,KC,0,6,1,KC,TB,1,0,0,1,\n"
	lines, err := s.ReadDefense(strings.NewReader(box), strings.NewReader(pbp))
	if err != nil {
		t.Fatal(err)
	}
	for _, team := range []string{"KC", "TB"} {
		line, ok := lines[GameTeamKey{"g", team}]
		if !ok || line.Touchdowns != nil || (team == "KC" && line.Box == nil) {
			t.Fatalf("unexpected %s: %+v", team, line)
		}
	}
}
