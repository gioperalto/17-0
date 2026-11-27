package nfldata

import (
	"strings"
	"testing"
)

const leadershipGames = `game_id,season,game_type,week,gameday,away_team,away_score,home_team,home_score,away_coach,home_coach
b,2018,REG,2,2018-09-16,CLE,21,SD,14,Second Coach,Other Coach
a,2018,REG,1,2018-09-09,LAC,14,CLE,21,Other Coach,First Coach
c,2018,POST,3,2019-01-06,CLE,21,LAC,14,Playoff Coach,Other Coach
d,2018,REG,3,2018-09-23,CLE,,LAC,,Future Coach,Other Coach
`
const termsHeader = "franchise,role,name,title,first_season,last_season,from,until,source\n"

func TestLeadTermsRejectOverlapAndMissingSource(t *testing.T) {
	const owner = "CLE,owner,Group,Controlling ownership,2018,2018,,,https://example.org/owner\n"
	for _, bad := range []string{
		owner + "CLE,owner,Other,Owner,2018,2019,2018-09-16,,https://example.org/other\n",
		"CLE,owner,Group,Owner,2018,2018,,,\n",
		"CLE,owner,Group,Owner,2018,2018,2018-09-16,2018-09-09,https://example.org/owner\n",
		"CLE,interim_coach,Coach,Interim Head Coach,2018,2018,,,https://example.org/interim\n",
	} {
		if _, err := readLeadTerms(strings.NewReader(termsHeader + bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestLeadershipJoinsTermsByGameDate(t *testing.T) {
	terms := termsHeader + `CLE,owner,Old,Controlling owner,2018,2018,,2018-09-16,https://example.org/sale
CLE,owner,New group,Controlling ownership group,2018,2018,2018-09-16,,https://example.org/sale
CLE,personnel,Executive,VP of Football Operations,2018,2018,2018-09-16,,https://example.org/title
CLE,interim_coach,Corrected Coach,Interim head coach,2018,2018,2018-09-16,,https://example.org/interim
`
	idx, err := ReadLeadership(strings.NewReader(leadershipGames), strings.NewReader(terms))
	if err != nil {
		t.Fatal(err)
	}
	cle, _ := idx.Lookup(2018, "CLE")
	if len(cle.Owners) != 2 || cle.Played[0].Owner.Name != "Old" || cle.Played[1].Owner.Name != "New group" {
		t.Fatalf("bad owner transition: %+v", cle.Played)
	}
	if len(cle.Personnel) != 1 || cle.Played[0].Personnel.Name != "" || cle.Played[1].Personnel.Title != "VP of Football Operations" {
		t.Fatalf("bad personnel context: %+v", cle.Played)
	}
	if cle.Coaches[1].InterimSource != "https://example.org/interim" || cle.Coaches[1].Name != "Corrected Coach" || cle.Played[1].ScheduleCoach != "Second Coach" {
		t.Fatalf("lost interim evidence: %+v", cle.Coaches)
	}
}

func TestLeadershipLeavesMissingCoachUnavailable(t *testing.T) {
	games := strings.Replace(leadershipGames, "First Coach", "NA", 1)
	idx, err := ReadLeadership(strings.NewReader(games), strings.NewReader(termsHeader))
	if err != nil {
		t.Fatal(err)
	}
	cle, _ := idx.Lookup(2018, "CLE")
	if cle.Played[0].Coach != "" || cle.Coaches[0].Name != "" || cle.Coaches[0].Source != "" || len(cle.Owners) != 0 || len(cle.Personnel) != 0 {
		t.Fatalf("missing role was filled: %+v", cle)
	}
}

func TestLeadershipUsesPlayedGamesInOrder(t *testing.T) {
	idx, err := ReadLeadership(strings.NewReader(leadershipGames), strings.NewReader(termsHeader))
	if err != nil {
		t.Fatal(err)
	}
	cle, ok := idx.Lookup(2018, "CLE")
	if !ok || cle.Games != 2 || len(cle.Coaches) != 2 || cle.Coaches[0].Name != "First Coach" || cle.Coaches[1].Name != "Second Coach" || cle.Coaches[0].Games != 1 || cle.Coaches[1].Games != 1 || cle.Coaches[1].InterimSource != "" {
		t.Fatalf("unexpected CLE: %+v", cle)
	}
	if _, ok := idx.Lookup(2017, "CLE"); ok {
		t.Fatal("filled an absent season")
	}
	la, ok := idx.Lookup(2018, "SD")
	if !ok || la.Team.Franchise != "LAC" || len(la.Coaches) != 1 || la.Coaches[0].Games != 2 {
		t.Fatalf("unexpected LAC: %+v", la)
	}
	cle.Coaches[0].Name = "mutated"
	again, _ := idx.Lookup(2018, "CLE")
	if again.Coaches[0].Name != "First Coach" {
		t.Fatal("lookup leaked index storage")
	}
}
