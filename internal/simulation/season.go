package simulation

import (
	"fmt"
	"slices"
)

// WinModel returns a win probability for a one-based game and its unavailable
// players. It must return a finite probability in [0, 1] and restoring one
// player must not lower that probability. For reproducible replays the model
// must be deterministic and free of RNG or state changes. Individual recoveries
// are evaluated with all other absences kept.
type WinModel func(game int, absent []string) float64

// Simulate connects the absence timeline to outcome replay. It chooses no
// probabilities or random draws itself.
func Simulate(draws [Games]float64, absences []Absence, winChance WinModel) (Season, error) {
	if winChance == nil {
		return Season{}, fmt.Errorf("missing win probability model")
	}
	return SimulateSeason(draws, absences, func(game, _ int, absent []string) float64 {
		return winChance(game, absent)
	})
}

// SimulateSeason evaluates the slate in order so that odds can depend on the
// actual entering record, including in individual recovery counterfactuals.
func SimulateSeason(draws [Games]float64, absences []Absence, winChance SeasonWinModel) (Season, error) {
	if winChance == nil {
		return Season{}, fmt.Errorf("missing win probability model")
	}
	timeline, err := BuildAvailability(absences)
	if err != nil {
		return Season{}, err
	}
	var season Season
	for i, absent := range timeline {
		input := GameInput{Draw: draws[i], WinChance: winChance(i+1, season.Losses, slices.Clone(absent))}
		for j, player := range absent {
			others := make([]string, 0, len(absent)-1)
			others = append(others, absent[:j]...)
			others = append(others, absent[j+1:]...)
			input.Recovery = append(input.Recovery, Recovery{PlayerID: player, WinChance: winChance(i+1, season.Losses, others)})
		}
		if err := season.applyGame(i, input); err != nil {
			return Season{}, err
		}
	}
	return season, nil
}
