package main

import (
	"slices"

	"github.com/gioperalto/17-0/internal/simulation"
)

type gameTimelineEntry struct {
	Number   int                   `json:"number"`
	Opponent string                `json:"opponent"`
	Venue    string                `json:"venue"`
	Won      bool                  `json:"won"`
	Wins     int                   `json:"wins"`
	Losses   int                   `json:"losses"`
	Absences []gameTimelineAbsence `json:"absences,omitempty"`
}

type gameTimelineAbsence struct {
	Player   string `json:"player"`
	Decisive bool   `json:"decisive"`
}

func seasonTimeline(season simulation.Season, names map[string]string) []gameTimelineEntry {
	rows := make([]gameTimelineEntry, 0, simulation.Games)
	for i, game := range season.Games {
		row := gameTimelineEntry{Number: i + 1, Opponent: game.Opponent, Venue: game.Venue, Won: game.Won, Wins: game.EnteringWins, Losses: game.EnteringLosses}
		if game.Won {
			row.Wins++
		} else {
			row.Losses++
		}
		for _, id := range game.Absent {
			name := names[id]
			if name == "" {
				name = "An unavailable player"
			}
			row.Absences = append(row.Absences, gameTimelineAbsence{Player: name, Decisive: !game.Won && slices.Contains(game.CostWin, id)})
		}
		rows = append(rows, row)
	}
	return rows
}
