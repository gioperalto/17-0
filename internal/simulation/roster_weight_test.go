package simulation

import (
	"math"
	"testing"
)

func TestRosterAndOrganizationRedistribution(t *testing.T) {
	logit := func(rating, org, opponent float64, absent bool) float64 {
		model := mustWinModel(t, []RatedPlayer{{"qb", "QB", rating}}, org, org, [Games]Matchup{{OpponentMargin: opponent}})
		var ids []string
		if absent {
			ids = []string{"qb"}
		}
		p := model(1, ids)
		return math.Log(p / (1 - p))
	}
	for _, tc := range []struct {
		name      string
		got, want float64
	}{
		{"neutral organization anchor", logit(94, 50, 0, false), EliteAverageCoachingLogOdds - 1.2*.04},
		{"roster rating", logit(90, 50, 0, false) - logit(80, 50, 0, false), 1.2 * .04 * 10},
		{"elite rating", logit(100, 50, 0, false) - logit(95, 50, 0, false), 1.2 * (.04 + .018) * 5},
		{"weak role", logit(65, 50, 0, false) - logit(55, 50, 0, false), 1.2 * (.04 + .012) * 10},
		{"absence and lost elite bonus", logit(95, 50, 0, false) - logit(95, 50, 0, true), 1.2 * (.55 + .012)},
		{"weak organization", logit(90, 50, 0, false) - logit(90, 20, 0, false), .8 * (EliteAverageCoachingLogOdds - EliteWeakerCoachingLogOdds)},
		{"strong organization", logit(90, 80, 0, false) - logit(90, 50, 0, false), .8 * (EliteStrongCoachingLogOdds - EliteAverageCoachingLogOdds)},
		{"opponent unchanged", logit(90, 50, 0, false) - logit(90, 50, 5, false), .12 * 5},
	} {
		if math.Abs(tc.got-tc.want) > 1e-10 {
			t.Errorf("%s: got %.8f, want %.8f", tc.name, tc.got, tc.want)
		}
	}
}
