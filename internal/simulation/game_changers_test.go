package simulation

import (
	"math"
	"testing"
)

func TestElitePlayerHasMoreImpactWhileAvailable(t *testing.T) {
	roster := []RatedPlayer{{"qb", "QB", 90}, {"wr", "WR", 80}}
	odds := func(rating float64, absent []string) float64 {
		roster[1].Rating = rating
		return mustWinModel(t, roster, 50, 50, [Games]Matchup{})(1, absent)
	}
	logit := func(p float64) float64 { return math.Log(p / (1 - p)) }
	if logit(odds(99, nil))-logit(odds(95, nil)) <= 1.5*(logit(odds(93, nil))-logit(odds(89, nil))) {
		t.Fatal("ratings in the elite tier should improve game odds more per point")
	}
	if odds(95, nil)-odds(94.99, nil) < .001 {
		t.Fatal("95 should start the game-changer bonus")
	}
	if odds(99, nil)-odds(99, []string{"wr"}) <= odds(93, nil)-odds(93, []string{"wr"}) {
		t.Fatal("an elite player should not retain the game-changer bonus while out")
	}
}

func TestWeakCriticalSlotsWorsenSeasonAtSameRosterMean(t *testing.T) {
	roster := []RatedPlayer{{"qb", "QB", 80}, {"rb", "RB", 30}, {"wr", "WR", 30}, {"wr2", "WR", 30}, {"te", "TE", 80}, {"dst", "D/ST", 80}, {"k", "K", 80}}
	badFinish := func() float64 {
		model, err := NewSeasonWinModel(roster, 50, 50, [Games]Matchup{})
		if err != nil {
			t.Fatal(err)
		}
		p := recordDistribution(model, nil)
		return p[13] + p[14] + p[15] + p[16] + p[17]
	}
	baseline := badFinish()
	for i, role := range []int{0, 5, 6} {
		j := i + 1
		roster[j].Rating, roster[role].Rating = roster[role].Rating, roster[j].Rating
		if badFinish() <= baseline*1.3 {
			t.Errorf("a weak %s should independently raise the odds of four or fewer wins", roster[role].Role)
		}
		roster[j].Rating, roster[role].Rating = roster[role].Rating, roster[j].Rating
	}
	for i, role := range []int{0, 5, 6} {
		j := i + 1
		roster[j].Rating, roster[role].Rating = roster[role].Rating, roster[j].Rating
	}
	if badFinish() <= baseline*2 {
		t.Error("weak QB, D/ST and kicker penalties should compound")
	}
}
