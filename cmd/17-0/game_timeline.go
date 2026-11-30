package main

import "github.com/gioperalto/17-0/internal/simulation"

type gameTimelineEntry struct {
	Number   int    `json:"number"`
	Opponent string `json:"opponent"`
	Venue    string `json:"venue"`
	Won      bool   `json:"won"`
	Wins     int    `json:"wins"`
	Losses   int    `json:"losses"`
	// Use a new wire key: an already-open legacy client interprets an
	// absences entry without decisive as proof the injury didn't flip the loss.
	Absences []gameTimelineAbsence `json:"injuries,omitempty"`
}

type gameTimelineAbsence struct {
	Player string `json:"player"`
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
			row.Absences = append(row.Absences, gameTimelineAbsence{Player: name})
		}
		rows = append(rows, row)
	}
	return rows
}
