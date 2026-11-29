// Package headtohead defines the ranked matchmaking rules for single games.
package headtohead

import (
	"math"
	"time"
)

const (
	MinScore      = 0
	MaxScore      = 2400
	StartingScore = 1000
)

// LeagueName returns the player-facing name for the score's league.
func LeagueName(score int) string {
	return [...]string{"Garbage Time", "Rookie League", "Pro League", "Contender League", "Elite League"}[League(score)-1]
}

// League returns the one-based tier for a score, from lowest to highest.
func League(score int) int {
	switch {
	case score < 1000:
		return 1
	case score < 1200:
		return 2
	case score < 1600:
		return 3
	case score < 2000:
		return 4
	default:
		return 5
	}
}

// Settle computes both new scores from their pre-match values. At a boundary
// only the side that would exceed the score range has its movement clipped.
func Settle(winner, loser int) (winnerAfter, loserAfter int) {
	winner = min(MaxScore, max(MinScore, winner))
	loser = min(MaxScore, max(MinScore, loser))
	expected := 1 / (1 + math.Pow(10, float64(loser-winner)/400))
	movement := max(1, int(math.Round(32*(1-expected))))
	return min(MaxScore, winner+movement), max(MinScore, loser-movement)
}

type QueueEntry struct {
	PlayerID string
	Score    int
	Joined   time.Time
}

// FindOpponent prefers the same league, then the next closest available
// league. Within a distance use queue arrival order, then a stable ID to
// break ties. Callers must supply only eligible, unclaimed queue entries.
func FindOpponent(player QueueEntry, entries []QueueEntry) (QueueEntry, bool) {
	var best QueueEntry
	bestDistance := 5
	for _, other := range entries {
		if other.PlayerID == "" || other.PlayerID == player.PlayerID {
			continue
		}
		delta := League(other.Score) - League(player.Score)
		distance := max(delta, -delta)
		if distance < bestDistance || distance == bestDistance && (other.Joined.Before(best.Joined) || other.Joined.Equal(best.Joined) && other.PlayerID < best.PlayerID) {
			best, bestDistance = other, distance
		}
	}
	return best, bestDistance < 5
}
