package nfldata

import (
	"strings"
	"testing"
)

func TestRegularSeasonMarginCountsOnlyPlayedRegularSeasonGames(t *testing.T) {
	s, err := ReadSchedule(strings.NewReader(`game_id,season,game_type,week,away_team,away_score,home_team,home_score
one,2022,REG,1,BUF,20,CIN,20
two,2022,REG,2,CIN,30,BUF,21
three,2022,REG,3,BUF,,CIN,
four,2022,POST,4,BUF,50,CIN,0
five,2023,REG,1,BUF,50,CIN,0
`))
	if err != nil {
		t.Fatal(err)
	}
	if total, played := s.RegularSeasonMargin(2022, "BUF"); total != -9 || played != 2 {
		t.Fatalf("BUF: got margin %d over %d games, want -9 over 2", total, played)
	}
	if total, played := s.RegularSeasonMargin(2022, "CIN"); total != 9 || played != 2 {
		t.Fatalf("CIN: got margin %d over %d games, want 9 over 2", total, played)
	}
	if total, played := s.RegularSeasonMargin(2022, "KC"); total != 0 || played != 0 {
		t.Fatalf("missing team: got margin %d over %d games, want no evidence", total, played)
	}
}
