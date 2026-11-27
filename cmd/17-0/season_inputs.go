package main

import (
	"fmt"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/simulation"
)

type seasonPlayer struct {
	Draw   catalog.TeamKey
	Player catalog.Candidate
}

type seasonInputs struct {
	Franchise  catalog.TeamKey
	Leadership catalog.LeadershipSummary
	Roster     [len(gameSlots)]seasonPlayer
	Games      [simulation.Games]catalog.OpponentContext
}

// resolveSeasonInputs joins the locked roster and franchise independently.
// It preserves available evidence without assigning ratings, venues, or odds.
func resolveSeasonInputs(index *catalog.Index, contexts *catalog.SeasonContextIndex, state draft.State, seed [32]byte) (seasonInputs, error) {
	if index == nil || contexts == nil || !state.Complete() {
		return seasonInputs{}, fmt.Errorf("simulation requires a completed roster and historical context")
	}
	row, ok := contexts.Lookup(state.Franchise)
	if !ok || len(row.Opponents) != simulation.Games {
		return seasonInputs{}, fmt.Errorf("missing complete franchise schedule")
	}
	inputs := seasonInputs{Franchise: state.Franchise, Leadership: row.Leadership}
	for _, slot := range gameSlots {
		pick := state.Roster[slot.slot]
		for _, candidate := range index.Candidates(pick.Draw, slot.role) {
			if candidate.ID == pick.ID {
				inputs.Roster[slot.slot] = seasonPlayer{Draw: pick.Draw, Player: candidate}
				break
			}
		}
		if inputs.Roster[slot.slot].Player.ID == "" {
			return seasonInputs{}, fmt.Errorf("missing locked candidate for %s", slot.name)
		}
	}
	for game, slot := range simulation.ScheduleOrder(seed) {
		inputs.Games[game] = row.Opponents[slot]
	}
	return inputs, nil
}
