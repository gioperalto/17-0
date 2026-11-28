package simulation

import (
	"math"
	"testing"
)

func TestHealthyEliteWeakDivisionTargets(t *testing.T) {
	roster := []RatedPlayer{{"qb", "QB", 95}, {"rb", "RB", 95}, {"wr1", "WR", 95}, {"wr2", "WR", 95}, {"te", "TE", 95}, {"dst", "D/ST", 95}, {"k", "K", 95}}
	var slate [Games]Matchup
	for i := 0; i < 16; i += 2 {
		slate[i].Field, slate[i+1].Field = Home, Away
	}
	for i := range 6 {
		slate[i].OpponentMargin = -4
	}
	for _, tt := range []struct{ org, perfect, min15 float64 }{{20, .0142, .25}, {50, .0497, .55}, {80, .1144, .80}} {
		model, err := NewSeasonWinModel(roster, tt.org, tt.org, slate)
		if err != nil {
			t.Fatal(err)
		}
		p := recordDistribution(model, nil)
		t.Logf("organization %.0f: 17-0 %.4f; 16-1 %.4f; 15-2 %.4f; 15+ %.4f", tt.org, p[0], p[1], p[2], p[0]+p[1]+p[2])
		if math.Abs(p[0]-tt.perfect) > .001 || p[0]+p[1]+p[2] < tt.min15 {
			t.Errorf("organization %.0f outside targets", tt.org)
		}
		if tt.org == 80 && math.Abs(p[1]-.526) > .01 {
			t.Error("16–1 outside target")
		}
		injured := recordDistribution(model, []string{"qb"})
		if injured[0] >= p[0] {
			t.Error("absence should reduce perfect-season odds")
		}
		harder := slate
		for i := range 6 {
			harder[i].OpponentMargin = 4
		}
		hard, err := NewSeasonWinModel(roster, tt.org, tt.org, harder)
		if err != nil {
			t.Fatal(err)
		}
		if q := recordDistribution(hard, nil); q[0] >= p[0] || q[0]+q[1]+q[2] >= p[0]+p[1]+p[2] {
			t.Error("stronger division should make a top finish harder")
		}
	}
}

func recordDistribution(model SeasonWinModel, absent []string) [Games + 1]float64 {
	var p [Games + 1]float64
	p[0] = 1
	for game := 1; game <= Games; game++ {
		var next [Games + 1]float64
		for losses := 0; losses < game; losses++ {
			win := model(game, losses, absent)
			next[losses] += p[losses] * win
			next[losses+1] += p[losses] * (1 - win)
		}
		p = next
	}
	return p
}

func TestRecordAwareRecoveryUsesSameEnteringRecordAndDraw(t *testing.T) {
	var draws [Games]float64
	draws[0], draws[1], draws[2] = .9, .5, .5
	season, err := SimulateSeason(draws, []Absence{{PlayerID: "qb", FirstMissed: 2, Duration: 1}}, func(game, losses int, absent []string) float64 {
		if game == 1 {
			return .8
		}
		if game == 2 && losses == 1 {
			if len(absent) > 0 {
				return .4
			}
			return .6
		}
		if game == 3 && losses == 2 {
			return .7
		}
		return .1
	})
	if err != nil {
		t.Fatal(err)
	}
	if g := season.Games[1]; g.Won || g.EnteringLosses != 1 || len(g.CostWin) != 1 || g.CostWin[0] != "qb" {
		t.Fatalf("bad counterfactual: %+v", g)
	}
	if !season.Games[2].Won {
		t.Fatal("actual path did not retain both losses")
	}
}
