package simulation

import (
	"math"
	"testing"
)

func TestWinModelReferenceSlate(t *testing.T) {
	roster := []RatedPlayer{
		{"qb", "QB", 94}, {"rb", "RB", 96}, {"wr1", "WR", 95},
		{"wr2", "WR", 95}, {"te", "TE", 95}, {"dst", "D/ST", 95}, {"k", "K", 95},
	}
	var matchups [Games]Matchup
	for i := range 8 {
		matchups[i].Field = Home
		matchups[i+8].Field = Away
	}
	for _, tc := range []struct {
		name           string
		coaching, want float64
	}{
		{"weaker", 20, 1.0 / 500}, {"average", 50, 1.0 / 100}, {"strong", 80, 1.0 / 50},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model, err := NewWinModel(roster, 50, tc.coaching, matchups)
			if err != nil {
				t.Fatal(err)
			}
			got := seasonWinProbability(model)
			if math.Abs(got/tc.want-1) > 0.05 || !probability(got) {
				t.Errorf("perfect-season probability %.6f, want approximately %.6f", got, tc.want)
			}
		})
	}
}

func seasonWinProbability(model WinModel) float64 {
	p := 1.0
	for game := 1; game <= Games; game++ {
		p *= model(game, nil)
	}
	return p
}

func TestWinModelOwnershipImprovesSeasonOdds(t *testing.T) {
	roster := []RatedPlayer{{"qb", "QB", 95}}
	for _, coaching := range []float64{0, 20, 50, 80, 100} {
		weak := seasonWinProbability(mustWinModel(t, roster, 20, coaching, [Games]Matchup{}))
		average := seasonWinProbability(mustWinModel(t, roster, 50, coaching, [Games]Matchup{}))
		strong := seasonWinProbability(mustWinModel(t, roster, 80, coaching, [Games]Matchup{}))
		if !(weak < average && average < strong) {
			t.Errorf("coaching %g: want increasing season probabilities with ownership, got %g, %g, %g", coaching, weak, average, strong)
		}
	}
}

func TestWinModelStrongerOpponentLowersOdds(t *testing.T) {
	var matchups [Games]Matchup
	matchups[0].OpponentMargin = -5
	matchups[Games-1].OpponentMargin = 5
	model := mustWinModel(t, []RatedPlayer{{"qb", "QB", 95}}, 50, 50, matchups)
	weak, average, strong := model(1, nil), model(2, nil), model(Games, nil)
	if !(weak > average && average > strong) {
		t.Errorf("want decreasing win chances against stronger opponents, got %g, %g, %g", weak, average, strong)
	}
}

func TestWinModelRoleAwareAbsences(t *testing.T) {
	model := mustWinModel(t, []RatedPlayer{{"qb", "QB", 95}, {"k", "K", 95}}, 50, 50, [Games]Matchup{})
	healthy := model(1, nil)
	qbOut, kickerOut := model(1, []string{"qb"}), model(1, []string{"k"})
	bothOut := model(1, []string{"qb", "k"})
	if !(bothOut < qbOut && qbOut < kickerOut && kickerOut < healthy) {
		t.Fatalf("want both < QB < kicker < healthy, got %g, %g, %g, %g", bothOut, qbOut, kickerOut, healthy)
	}
	if got := model(1, []string{"k", "qb", "qb"}); got != bothOut {
		t.Errorf("reordered and repeated unavailable players changed odds: %g != %g", got, bothOut)
	}
}

func TestWinModelRecoveryReplay(t *testing.T) {
	model := mustWinModel(t, []RatedPlayer{{"qb", "QB", 95}}, 50, 50, [Games]Matchup{})
	var draws [Games]float64
	draws[0] = (model(1, nil) + model(1, []string{"qb"})) / 2
	draws[1], draws[2], draws[3] = draws[0], 0.99, draws[0]
	season, err := Simulate(draws, []Absence{{PlayerID: "qb", FirstMissed: 2, Duration: 2}}, model)
	if err != nil {
		t.Fatal(err)
	}
	before, flipped, notFlipped, after := season.Games[0], season.Games[1], season.Games[2], season.Games[3]
	if !before.Won || !after.Won {
		t.Error("absence changed a game outside its interval")
	}
	if flipped.Won || len(flipped.CostWin) != 1 || flipped.CostWin[0] != "qb" {
		t.Errorf("game 2: want loss that flips with QB restored, got %+v", flipped)
	}
	if notFlipped.Won || len(notFlipped.CostWin) != 0 {
		t.Errorf("game 3: want loss even with QB restored, got %+v", notFlipped)
	}
}

func TestNewWinModelRejectsInvalidInputs(t *testing.T) {
	valid := RatedPlayer{"qb", "QB", 100}
	for _, tc := range []struct {
		name        string
		roster      []RatedPlayer
		ownership   float64
		coaching    float64
		lastMatchup Matchup
	}{
		{"empty roster", nil, 50, 50, Matchup{}},
		{"empty ID", []RatedPlayer{{"", "QB", 50}}, 50, 50, Matchup{}},
		{"duplicate ID across roles", []RatedPlayer{valid, {"qb", "K", 0}}, 50, 50, Matchup{}},
		{"unknown role", []RatedPlayer{{"qb", "LB", 50}}, 50, 50, Matchup{}},
		{"rating below zero", []RatedPlayer{{"qb", "QB", -1}}, 50, 50, Matchup{}},
		{"rating above 100", []RatedPlayer{{"qb", "QB", 101}}, 50, 50, Matchup{}},
		{"NaN rating", []RatedPlayer{{"qb", "QB", math.NaN()}}, 50, 50, Matchup{}},
		{"infinite ownership", []RatedPlayer{valid}, math.Inf(1), 50, Matchup{}},
		{"ownership below zero", []RatedPlayer{valid}, -1, 50, Matchup{}},
		{"coaching above 100", []RatedPlayer{valid}, 50, 101, Matchup{}},
		{"NaN coaching", []RatedPlayer{valid}, 50, math.NaN(), Matchup{}},
		{"infinite margin", []RatedPlayer{valid}, 50, 50, Matchup{OpponentMargin: math.Inf(-1)}},
		{"NaN margin", []RatedPlayer{valid}, 50, 50, Matchup{OpponentMargin: math.NaN()}},
		{"unknown field", []RatedPlayer{valid}, 50, 50, Matchup{Field: Field(3)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var matchups [Games]Matchup
			matchups[Games-1] = tc.lastMatchup
			if model, err := NewWinModel(tc.roster, tc.ownership, tc.coaching, matchups); err == nil || model != nil {
				t.Errorf("expected no model and a validation error, got model=%t, err=%v", model != nil, err)
			}
		})
	}
}

func TestWinModelRejectsUnknownUnavailablePlayer(t *testing.T) {
	model := mustWinModel(t, []RatedPlayer{{"qb", "QB", 95}}, 50, 50, [Games]Matchup{})
	if _, err := Simulate([Games]float64{}, []Absence{{PlayerID: "unknown", FirstMissed: 1, Duration: 1}}, model); err == nil {
		t.Error("expected simulation to reject an absence for a player outside the roster")
	}
}

func TestWinModelRejectsOutOfRangeGame(t *testing.T) {
	model := mustWinModel(t, []RatedPlayer{{"qb", "QB", 95}}, 50, 50, [Games]Matchup{})
	for _, game := range []int{0, Games + 1} {
		if got := model(game, nil); !math.IsNaN(got) {
			t.Errorf("game %d: got %g, want NaN", game, got)
		}
	}
}

func TestWinModelHigherRosterRatingRaisesOdds(t *testing.T) {
	roster := []RatedPlayer{{"qb", "QB", 35}, {"wr", "WR", 50}}
	weak := mustWinModel(t, roster, 50, 50, [Games]Matchup{})(1, nil)
	roster[0].Rating = 95
	strong := mustWinModel(t, roster, 50, 50, [Games]Matchup{})(1, nil)
	if !(strong > weak) {
		t.Errorf("higher roster rating yielded %g, want more than %g", strong, weak)
	}
}

func TestWinModelKeepsPreparedInputs(t *testing.T) {
	roster := []RatedPlayer{{"qb", "QB", 0}, {"k", "K", 100}}
	var matchups [Games]Matchup
	matchups[0] = Matchup{OpponentMargin: 5, Field: Away}
	model := mustWinModel(t, roster, 0, 100, matchups)
	other := mustWinModel(t, roster, 0, 100, matchups)
	absent := []string{"qb"}
	want := model(1, absent)
	if !(want > 0 && want < 1) || other(1, absent) != want {
		t.Fatalf("same inputs yielded inconsistent or invalid odds: %g, %g", want, other(1, absent))
	}
	roster[0] = RatedPlayer{"replacement", "K", 100}
	matchups[0] = Matchup{}
	_ = model(2, nil)
	if got := model(1, absent); got != want {
		t.Errorf("odds changed after mutating constructor inputs: got %g, want %g", got, want)
	}
}

func TestWinModelReturnsBoundedOddsForFiniteMargins(t *testing.T) {
	var matchups [Games]Matchup
	matchups[0].OpponentMargin = -math.MaxFloat64
	matchups[1].OpponentMargin = math.MaxFloat64
	model := mustWinModel(t, []RatedPlayer{{"qb", "QB", 95}}, 50, 50, matchups)
	for game := 1; game <= Games; game++ {
		if got := model(game, nil); !probability(got) {
			t.Errorf("game %d: %g is not a probability", game, got)
		}
	}
}

func mustWinModel(t *testing.T, roster []RatedPlayer, ownership, coaching float64, matchups [Games]Matchup) WinModel {
	t.Helper()
	model, err := NewWinModel(roster, ownership, coaching, matchups)
	if err != nil {
		t.Fatal(err)
	}
	return model
}
