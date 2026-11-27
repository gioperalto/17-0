package simulation

import (
	"fmt"
	"slices"
)

// Absence is a fictional interval beginning with the one-based first missed
// game. Its duration may extend beyond the simulated regular season.
type Absence struct {
	PlayerID    string
	FirstMissed int
	Duration    int
}

// BuildAvailability lists unavailable players for each game in stable order.
// Index 0 is Game 1. Overlapping intervals for a player are rejected.
func BuildAvailability(absences []Absence) ([Games][]string, error) {
	var timeline [Games][]string
	seen := make(map[string]uint32, len(absences))
	for _, a := range absences {
		if a.PlayerID == "" || a.FirstMissed < 1 || a.FirstMissed > Games || a.Duration < 1 {
			return [Games][]string{}, fmt.Errorf("invalid simulated absence for %q", a.PlayerID)
		}
		start := a.FirstMissed - 1
		end := start + min(a.Duration, Games-start)
		for game := start; game < end; game++ {
			bit := uint32(1) << game
			if seen[a.PlayerID]&bit != 0 {
				return [Games][]string{}, fmt.Errorf("overlapping absence for %q in game %d", a.PlayerID, game+1)
			}
			seen[a.PlayerID] |= bit
			timeline[game] = append(timeline[game], a.PlayerID)
		}
	}
	for _, players := range timeline {
		slices.Sort(players)
	}
	return timeline, nil
}
