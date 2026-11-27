package nfldata

import (
	"fmt"
	"io"
)

// VenueEvidence indexes the venue from each team's perspective, independently
// of the nominal home-team designation at neutral sites.
type VenueEvidence struct {
	bySide map[gameTeam]string
}

// ReadVenueEvidence uses completed regular-season games from the same source
// as ReadSchedule. It records historical sites, not fictional schedule choices.
func ReadVenueEvidence(r io.Reader) (*VenueEvidence, error) {
	rows, err := readTable(r, scheduleColumns+" location")
	if err != nil {
		return nil, err
	}
	schedule, err := scheduleFromRows(rows)
	if err != nil {
		return nil, err
	}
	index := &VenueEvidence{bySide: make(map[gameTeam]string, len(schedule.byGame))}
	for _, r := range rows {
		if r["game_type"] != "REG" || missing(r["away_score"]) || missing(r["home_score"]) {
			continue
		}
		year, _ := nonnegative(r, "season") // Validated by scheduleFromRows.
		if year < 2000 {
			continue
		}
		away, _ := ResolveTeam(year, r["away_team"])
		home, _ := ResolveTeam(year, r["home_team"])
		id := r["game_id"]
		a, h := gameTeam{id, away.Franchise}, gameTeam{id, home.Franchise}
		switch r["location"] {
		case "Home":
			index.bySide[a], index.bySide[h] = "away", "home"
		case "Neutral":
			index.bySide[a], index.bySide[h] = "neutral", "neutral"
		default:
			return nil, fmt.Errorf("game %q: unknown location %q", id, r["location"])
		}
	}
	return index, nil
}

// Venue returns home, away, neutral, or the empty string if no observed venue
// exists for the completed game and canonical franchise key.
func (v *VenueEvidence) Venue(gameID, franchise string) string {
	return v.bySide[gameTeam{gameID, franchise}]
}
