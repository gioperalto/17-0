package nfldata

import (
	"strings"
	"testing"
)

func TestHistoricalTeams(t *testing.T) {
	for _, x := range []struct {
		year           int
		code, id, name string
	}{
		{2000, "LV", "LV", "Oakland Raiders"}, {2019, "OAK", "LV", "Oakland Raiders"}, {2020, "OAK", "LV", "Las Vegas Raiders"},
		{2015, "LAR", "LA", "St. Louis Rams"}, {2016, "STL", "LA", "Los Angeles Rams"},
		{2016, "LAC", "LAC", "San Diego Chargers"}, {2017, "SD", "LAC", "Los Angeles Chargers"},
		{2001, "HOU", "", ""}, {2002, "HOU", "HOU", "Houston Texans"},
		{2019, "WSH", "WAS", "Washington Redskins"}, {2020, "WAS", "WAS", "Washington Football Team"}, {2022, "WFT", "WAS", "Washington Commanders"},
		{2000, "ARI", "ARI", "Arizona Cardinals"}, {2020, "L.A.", "", ""},
	} {
		got, err := ResolveTeam(x.year, x.code)
		if x.id == "" {
			if err == nil {
				t.Errorf("%+v resolved to %+v", x, got)
			}
			continue
		}
		if err != nil || got.Franchise != x.id || got.Name != x.name {
			t.Errorf("%+v => %+v, %v", x, got, err)
		}
	}
}

func TestCompletedRegularSchedule(t *testing.T) {
	s, err := ReadSchedule(strings.NewReader("game_id,season,game_type,week,away_team,away_score,home_team,home_score\n" +
		"historical,2000,REG,1,SD,0,OAK,9\n" + "incomplete,2025,REG,2,KC,,LAC,\n" + "post,2025,WC,19,KC,7,LAC,0\n"))
	if err != nil {
		t.Fatal(err)
	}
	games := s.TeamGames(2000, "LAC")
	if len(games) != 1 || games[0].Opponent.Franchise != "LV" || games[0].PointsAgainst != 9 || games[0].PointsFor != 0 || len(s.TeamGames(2025, "LAC")) != 0 {
		t.Fatalf("%+v", games)
	}
}

func TestScheduleRejectsConflictingTeamWeek(t *testing.T) {
	_, err := ReadSchedule(strings.NewReader("game_id,season,game_type,week,away_team,away_score,home_team,home_score\na,2000,REG,1,SD,0,OAK,9\nb,2000,REG,1,LAC,0,KC,9\n"))
	if err == nil {
		t.Fatal("accepted a second game for the same team/week")
	}
}
