package nfldata

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

const projectionScheduleHeader = "game_id,season,game_type,week,gameday,away_team,away_score,home_team,home_score,away_coach,home_coach\n"

func projectionIndex(t *testing.T, games, terms string) *LeadershipIndex {
	t.Helper()
	idx, err := ReadLeadership(strings.NewReader(projectionScheduleHeader+games), strings.NewReader(termsHeader+terms))
	if err != nil {
		t.Fatal(err)
	}
	return idx
}

func TestLeadershipProjectionOwnershipUsesOnlyExactPriorTerm(t *testing.T) {
	idx := projectionIndex(t, `old,2016,REG,1,2016-09-11,SD,100,KC,0,Coach,Other
expired,2017,REG,1,2017-09-10,LAC,90,KC,0,Coach,Other
prior,2019,REG,1,2019-09-08,KC,7,LAC,21,Other,Coach
current,2020,REG,1,2020-09-13,LAC,0,KC,120,Coach,Other
handoff,2020,REG,3,2020-09-27,LAC,100,KC,0,Coach,Other
later,2020,REG,4,2020-10-04,LAC,100,KC,0,Coach,Other
future,2021,REG,1,2021-09-12,LAC,100,KC,0,Coach,Other
`, `LAC,owner,Group,Owner,2016,2017,,,https://example.org/owner
LAC,owner,Group,Owner,2018,2020,,2020-09-27,https://example.org/owner
LAC,owner,New,Owner,2020,2021,2020-09-27,,https://example.org/handoff
`)
	got, err := idx.ProjectLeadership(2020, "SD")
	if err != nil {
		t.Fatal(err)
	}
	want := []LeadershipSideEvidence{{"current", 1, 14}, {"handoff", 0, 0}, {"later", 0, 0}}
	checkRoleProjection(t, got.Ownership, want, (50+50*math.Tanh(1.0/17)+50+50)/3, true)
}

func checkRoleProjection(t *testing.T, got LeadershipRoleProjection, sides []LeadershipSideEvidence, score float64, estimated bool) {
	t.Helper()
	if len(got.Sides) != len(sides) || math.IsNaN(got.Score) || math.Abs(got.Score-score) > 1e-12 || got.Estimated != estimated {
		t.Fatalf("got %+v, want score %.12f, estimated %t, sides %+v", got, score, estimated, sides)
	}
	for i, want := range sides {
		if got.Sides[i] != want {
			t.Errorf("side %d: got %+v, want %+v", i, got.Sides[i], want)
		}
	}
}

func TestLeadershipProjectionCoachingStopsAtCurrentAssignmentBoundary(t *testing.T) {
	idx := projectionIndex(t, `too-old,2016,REG,1,2016-09-11,SD,99,KC,0,Coach,Other
lower-bound,2017,REG,1,2017-09-10,LAC,21,KC,7,Coach,Other
previous,2018,REG,1,2018-09-09,LAC,0,KC,14,Coach,Other
january,2019,REG,17,2020-01-05,LAC,28,KC,0,Coach,Other
opening,2020,REG,1,2020-09-13,LAC,80,KC,0,Coach,Other
after-bye,2020,REG,3,2020-09-27,LAC,80,KC,0,Coach,Other
interim,2020,REG,4,2020-10-04,LAC,80,KC,0,Coach,Other
return,2020,REG,5,2020-10-11,LAC,80,KC,0,Coach,Other
future,2021,REG,1,2021-09-12,LAC,80,KC,0,Coach,Other
`, `LAC,interim_coach,Coach,Interim Head Coach,2020,2020,2020-10-04,2020-10-11,https://example.org/interim
`)
	got, err := idx.ProjectLeadership(2020, "SD")
	if err != nil {
		t.Fatal(err)
	}
	matched := 50 + 50*math.Tanh(2.0/19)
	checkRoleProjection(t, got.Coaching, []LeadershipSideEvidence{
		{"opening", 3, 28}, {"after-bye", 3, 28}, {"interim", 0, 0}, {"return", 0, 0},
	}, (2*matched+100)/4, true)
}

func TestLeadershipProjectionCoachingDoesNotBridgeUnknownHistory(t *testing.T) {
	for _, tc := range []struct{ name, breakRow string }{
		{"missing season", ""},
		{"unknown coach", "break,2019,REG,2,2019-09-15,LAC,90,KC,0,NA,Other\n"},
		{"different coach", "break,2019,REG,2,2019-09-15,LAC,90,KC,0,Replacement,Other\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			idx := projectionIndex(t, `old,2018,REG,1,2018-09-09,LAC,90,KC,0,Coach,Other
`+tc.breakRow+`current,2020,REG,1,2020-09-13,LAC,80,KC,0,Coach,Other
`, "")
			got, err := idx.ProjectLeadership(2020, "LAC")
			if err != nil {
				t.Fatal(err)
			}
			want := []LeadershipSideEvidence{{"current", 0, 0}}
			checkRoleProjection(t, got.Coaching, want, 50, true)
			checkRoleProjection(t, got.Ownership, want, 50, true)
		})
	}
}

func TestLeadershipProjectionCoachingRetainsOnlyTheLatestPriorStint(t *testing.T) {
	idx := projectionIndex(t, `old,2019,REG,1,2019-09-08,KC,0,LAC,99,Other,Coach
vacancy,2019,REG,3,2019-09-15,KC,0,LAC,99,Other,NA
reappointed,2019,REG,2,2019-09-22,KC,21,LAC,7,Other,Coach
current,2020,REG,1,2020-09-13,LAC,80,KC,0,Coach,Other
`, "")
	got, err := idx.ProjectLeadership(2020, "LAC")
	if err != nil {
		t.Fatal(err)
	}
	checkRoleProjection(t, got.Coaching, []LeadershipSideEvidence{{"current", 1, -14}}, 50-50*math.Tanh(1.0/17), true)
}

func TestLeadershipProjectionRejectsUnplayedTarget(t *testing.T) {
	idx := projectionIndex(t, "unplayed,2020,REG,1,2020-09-13,LAC,,KC,,Coach,Other\n", "")
	if _, err := idx.ProjectLeadership(2020, "SD"); err == nil {
		t.Fatal("returned a score without any completed current game")
	}
}

func TestLeadershipProjectionKeepsRepresentablePriorDifferential(t *testing.T) {
	if strconv.IntSize < 64 {
		t.Skip("requires 64-bit schedule scores")
	}
	const early = "early,2019,REG,1,2019-09-08,"
	const late = "late,2019,REG,3,2019-09-22,"
	const win = "LAC,9223372036854775807,KC,0,Coach,Other\n"
	const loss = "LAC,0,KC,9223372036854775807,Coach,Other\n"
	const current = "current,2020,REG,1,2020-09-13,LAC,0,KC,0,Coach,Other\n"
	want := []LeadershipSideEvidence{{"current", 3, math.MaxInt64}}
	for _, tc := range []struct{ role, first, last, terms string }{
		{"ownership", win, loss, "LAC,owner,Group,Owner,2019,2020,,,https://example.org/owner\n"},
		// Coaching visits the prior games in reverse date order.
		{"coaching", loss, win, ""},
	} {
		t.Run(tc.role, func(t *testing.T) {
			idx := projectionIndex(t, early+tc.first+"middle,2019,REG,2,2019-09-15,"+win+late+tc.last+current, tc.terms)
			got, err := idx.ProjectLeadership(2020, "LAC")
			if err != nil {
				t.Fatal(err)
			}
			role := got.Ownership
			if tc.role == "coaching" {
				role = got.Coaching
			}
			checkRoleProjection(t, role, want, 100, true)
		})
	}
}

func TestLeadershipProjectionRejectsUnrepresentablePriorDifferential(t *testing.T) {
	if strconv.IntSize < 64 {
		t.Skip("requires 64-bit schedule scores")
	}
	idx := projectionIndex(t, `prior1,2019,REG,1,2019-09-08,LAC,9223372036854775807,KC,0,Coach,Other
prior2,2019,REG,2,2019-09-15,LAC,9223372036854775807,KC,0,Coach,Other
current,2020,REG,1,2020-09-13,LAC,0,KC,0,Coach,Other
`, "")
	for _, team := range []string{"LAC", "KC"} {
		if _, err := idx.ProjectLeadership(2020, team); err == nil || !strings.Contains(err.Error(), "point differential overflow") {
			t.Errorf("%s: expected overflow error, got %v", team, err)
		}
	}
}
