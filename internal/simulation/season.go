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
	timeline, err := BuildAvailability(absences)
	if err != nil {
		return Season{}, err
	}
	var inputs [Games]GameInput
	for i, absent := range timeline {
		input := GameInput{Draw: draws[i], WinChance: winChance(i+1, slices.Clone(absent))}
		for j, player := range absent {
			others := make([]string, 0, len(absent)-1)
			others = append(others, absent[:j]...)
			others = append(others, absent[j+1:]...)
			input.Recovery = append(input.Recovery, Recovery{PlayerID: player, WinChance: winChance(i+1, others)})
		}
		inputs[i] = input
	}
	return Replay(inputs)
}
