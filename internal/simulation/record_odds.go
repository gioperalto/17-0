package simulation

import "math"

// SeasonWinModel uses the actual entering loss count. Recovery checks evaluate
// the same game and entering record with only the specified absence removed.
type SeasonWinModel func(game, enteringLosses int, absent []string) float64

// NewSeasonWinModel tilts the base matchup distribution toward strong finishes.
// It does not preselect a record. Each game still uses its own matchup, site,
// injuries, and independent draw. Future-value weights use healthy matchup
// odds; realized absences affect only the current game's odds.
func NewSeasonWinModel(roster []RatedPlayer, ownership, coaching float64, matchups [Games]Matchup) (SeasonWinModel, error) {
	base, err := NewWinModel(roster, ownership, coaching, matchups)
	if err != nil {
		return nil, err
	}
	var value [Games + 1][Games + 1]float64
	for losses := range value[Games] {
		value[Games][losses] = 1
	}
	value[Games][0], value[Games][1], value[Games][2] = 4.1223, 6.6176, 1.8
	for i := Games - 1; i >= 0; i-- {
		p := base(i+1, nil)
		for losses := 0; losses <= i; losses++ {
			value[i][losses] = p*value[i+1][losses] + (1-p)*value[i+1][losses+1]
		}
	}
	return func(game, losses int, absent []string) float64 {
		if game < 1 || game > Games || losses < 0 || losses >= game {
			return math.NaN()
		}
		p := base(game, absent)
		win, loss := p*value[game][losses], (1-p)*value[game][losses+1]
		return win / (win + loss)
	}, nil
}
