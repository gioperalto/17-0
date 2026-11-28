package main

import (
	"fmt"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/simulation"
)

// playableSeasonRunner composes the deterministic models without enabling them at startup.
func playableSeasonRunner(index *catalog.Index, contexts *catalog.SeasonContextIndex) seasonRunner {
	return func(state draft.State, seed [32]byte) (simulation.Season, error) {
		inputs, err := resolveSeasonInputs(index, contexts, state, seed)
		if err != nil {
			return simulation.Season{}, err
		}
		context, ok := contexts.Lookup(inputs.Franchise)
		if !ok || context.RatingInputs == nil {
			return simulation.Season{}, fmt.Errorf("missing rated franchise context")
		}
		venues, err := seasonVenues(inputs.Games, seed)
		if err != nil {
			return simulation.Season{}, err
		}
		var matchups [simulation.Games]simulation.Matchup
		for i, opponent := range inputs.Games {
			margin, err := seasonOpponentMargin(opponent)
			if err != nil {
				return simulation.Season{}, err
			}
			field := simulation.Neutral
			switch venues[i] {
			case "home":
				field = simulation.Home
			case "away":
				field = simulation.Away
			case "neutral":
			default:
				return simulation.Season{}, fmt.Errorf("invalid fictional venue for game %d", i+1)
			}
			matchups[i] = simulation.Matchup{OpponentMargin: margin, Field: field}
		}
		var roster [len(gameSlots)]simulation.RatedPlayer
		var availability [len(gameSlots)]simulation.AvailabilityPlayer
		for i, slot := range gameSlots {
			p := inputs.Roster[slot.slot].Player
			if p.Rating == nil {
				return simulation.Season{}, fmt.Errorf("missing draft rating for %s", slot.name)
			}
			severe, known := seasonReportEvidence(p.Injury)
			roster[i] = simulation.RatedPlayer{ID: p.ID, Role: slot.role, Rating: *p.Rating}
			availability[i] = simulation.AvailabilityPlayer{ID: p.ID, Role: slot.role, InjuryWeeks: severe, ReportedWeeks: known}
		}
		model, err := simulation.NewWinModel(roster[:], context.RatingInputs.Ownership, context.RatingInputs.Coaching, matchups)
		if err != nil {
			return simulation.Season{}, err
		}
		absences, err := simulation.GenerateAbsences(seed, availability[:])
		if err != nil {
			return simulation.Season{}, err
		}
		season, err := simulation.Simulate(simulation.OutcomeDraws(seed), absences, model)
		if err != nil {
			return simulation.Season{}, err
		}
		for i, opponent := range inputs.Games {
			name := index.TeamName(catalog.TeamKey{Franchise: opponent.Opponent, Season: inputs.Franchise.Season})
			if name == "" {
				name = opponent.Opponent
			}
			season.Games[i].Opponent, season.Games[i].Venue = name, venues[i]
		}
		return season, nil
	}
}
