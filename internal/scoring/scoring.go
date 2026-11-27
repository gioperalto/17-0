// Package scoring converts normalized game lines into 17-0 fantasy scores.
package scoring

import (
	"math/big"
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
	exact                   [3]*big.Rat // original values, before display rounding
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
	var total big.Int
	for _, x := range sorted {
		var term big.Int
		total.Add(&total, term.SetInt64(int64(x)))
	}
	quantile := func(q int) *big.Rat {
		at := q * (n - 1)
		i, rem := at/4, int64(at%4)
		lo := big.NewRat(int64(sorted[i]), 100)
		if rem == 0 {
			return lo
		}
		hi := big.NewRat(int64(sorted[i+1]), 100)
		return lo.Add(lo, hi.Sub(hi, lo).Mul(hi, big.NewRat(rem, 4)))
	}
	den := new(big.Int).Mul(big.NewInt(int64(n)), big.NewInt(100))
	exact := [3]*big.Rat{new(big.Rat).SetFrac(&total, den), quantile(1), quantile(3)}
	avg, _ := exact[0].Float64()
	floor, _ := exact[1].Float64()
	ceil, _ := exact[2].Float64()
	return Summary{Games: n, Average: avg, Floor: floor, Ceiling: ceil, exact: exact}, true
}
