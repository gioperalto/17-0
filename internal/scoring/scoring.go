// Package scoring converts normalized game lines into 17-0 fantasy scores.
package scoring

import (
	"slices"

	"github.com/gioperalto/17-0/internal/nfldata"
)

// Points stores hundredths of a fantasy point, including negative scores.
type Points int

func Offense(g nfldata.OffenseLine) Points {
	conversions := g.PassingTwoPoint + g.RushingTwoPoint + g.ReceivingTwoPoint
	fumbles := g.SackFumblesLost + g.RushingFumblesLost + g.ReceivingFumblesLost
	return Points(4*g.PassingYards + 400*g.PassingTDs - 200*g.PassingInterceptions +
		10*(g.RushingYards+g.ReceivingYards) + 600*(g.RushingTDs+g.ReceivingTDs) +
		50*g.Receptions + 200*(conversions-fumbles))
}

// Kicker reports whether all information needed for scoring was recorded.
func Kicker(g nfldata.KickerLine) (Points, bool) {
	if !g.MadeDistances.Complete || len(g.MadeDistances.Yards) != g.FieldGoals.Made {
		return 0, false
	}
	score := g.ExtraPoints.Made - g.ExtraPoints.Missed - g.ExtraPoints.Blocked - g.FieldGoals.Missed - g.FieldGoals.Blocked
	for _, yards := range g.MadeDistances.Yards {
		switch {
		case yards >= 50:
			score += 5
		case yards >= 40:
			score += 4
		default:
			score += 3
		}
	}
	return Points(score * 100), true
}

// Defense uses the opponent's final scoreboard points, including all units.
func Defense(g nfldata.DefenseLine) (Points, bool) {
	if g.Box == nil || g.Touchdowns == nil {
		return 0, false
	}
	b, td := g.Box, g.Touchdowns
	score := b.Sacks + 2*(b.Interceptions+b.OpponentFumbleRecoveries+b.Safeties) +
		6*(td.Defense+td.PuntReturn+td.KickoffReturn+td.OtherKickPlay)
	switch n := g.PointsAgainst; {
	case n == 0:
		score += 10
	case n <= 6:
		score += 7
	case n <= 13:
		score += 4
	case n <= 20:
		score++
	case n <= 27:
	case n <= 34:
		score--
	default:
		score -= 4
	}
	return Points(score * 100), true
}

type Summary struct {
	Games                   int
	Average, Floor, Ceiling float64
}

// Summarize accepts scored games only. Zero is an observation; no games means
// no summary. Values are returned in fantasy points (not hundredths).
func Summarize(scores []Points) (Summary, bool) {
	n := len(scores)
	if n == 0 {
		return Summary{}, false
	}
	sorted := slices.Clone(scores)
	slices.Sort(sorted)
	var total int64
	for _, x := range sorted {
		total += int64(x)
	}
	quantile := func(p float64) float64 {
		at := p * float64(n-1)
		i := int(at)
		lo := float64(sorted[i])
		if i+1 == n {
			return lo / 100
		}
		hi := float64(sorted[i+1])
		return (lo + (at-float64(i))*(hi-lo)) / 100
	}
	return Summary{Games: n, Average: float64(total) / (100 * float64(n)), Floor: quantile(.25), Ceiling: quantile(.75)}, true
}
