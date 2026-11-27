package scoring

import (
	"cmp"
	"fmt"
	"math"
	"math/big"
	"slices"
	"sort"
)

type Candidate struct {
	Season                  int
	Franchise, Position, ID string
	Summary
}

type SeasonRole struct {
	Season   int
	Position string
}
type TeamRole struct {
	Season              int
	Franchise, Position string
}

type RankedCandidate struct {
	Candidate
	Rating, AveragePercentile, FloorPercentile, CeilingPercentile float64
	OverallRank                                                   int // zero when the season/position has no comparison population
	Fallback                                                      bool
	ratingKey, averageKey                                         *big.Rat
}

type Rankings struct {
	ByPosition   map[string][]RankedCandidate
	ByTeam       map[TeamRole][]RankedCandidate
	NoComparison []SeasonRole
}

func RankCandidates(in []Candidate) (Rankings, error) {
	result := Rankings{ByPosition: make(map[string][]RankedCandidate), ByTeam: make(map[TeamRole][]RankedCandidate)}
	groups := make(map[SeasonRole][]Candidate)
	seen := make(map[struct {
		season        int
		franchise, id string
	}]bool)
	for _, c := range in {
		if c.Season < 2000 || c.Franchise == "" || c.ID == "" || c.Games < 1 || c.Floor > c.Ceiling {
			return Rankings{}, fmt.Errorf("invalid candidate: %+v", c)
		}
		switch c.Position {
		case "QB", "RB", "WR", "TE", "D/ST", "K":
		default:
			return Rankings{}, fmt.Errorf("invalid ranking position %q", c.Position)
		}
		for _, n := range measures(c) {
			if math.IsNaN(n) || math.IsInf(n, 0) {
				return Rankings{}, fmt.Errorf("nonfinite summary for %q", c.ID)
			}
		}
		id := struct {
			season        int
			franchise, id string
		}{c.Season, c.Franchise, c.ID}
		if seen[id] {
			return Rankings{}, fmt.Errorf("duplicate candidate %d %s %s", c.Season, c.Franchise, c.ID)
		}
		seen[id] = true
		key := SeasonRole{c.Season, c.Position}
		groups[key] = append(groups[key], c)
	}
	for key, group := range groups {
		var raw [3][]*big.Rat
		var adjusted [3][]*big.Rat
		var prior [3]*big.Rat
		for _, c := range group {
			if c.Games >= 3 {
				for i, v := range exactMeasures(c) {
					raw[i] = append(raw[i], v)
				}
			}
		}
		if len(raw[0]) == 0 {
			result.NoComparison = append(result.NoComparison, key)
			for _, c := range group {
				k := TeamRole{c.Season, c.Franchise, c.Position}
				result.ByTeam[k] = append(result.ByTeam[k], RankedCandidate{Candidate: c, Fallback: true})
			}
			continue
		}
		for i := range raw {
			slices.SortFunc(raw[i], (*big.Rat).Cmp)
			n := len(raw[i])
			median := new(big.Rat).Add(raw[i][(n-1)/2], raw[i][n/2])
			prior[i] = median.Quo(median, big.NewRat(2, 1))
		}
		for _, c := range group {
			if c.Games >= 3 {
				for i, v := range exactMeasures(c) {
					adjusted[i] = append(adjusted[i], shrink(v, prior[i], c.Games))
				}
			}
		}
		for i := range adjusted {
			slices.SortFunc(adjusted[i], (*big.Rat).Cmp)
		}
		for _, c := range group {
			var p [3]int64
			var d int64
			for i, v := range exactMeasures(c) {
				p[i], d = percentileRank(adjusted[i], shrink(v, prior[i], c.Games))
			}
			ratingKey := big.NewRat(70*p[0]+20*p[1]+10*p[2], d)
			averageKey := big.NewRat(100*p[0], d)
			rating, _ := ratingKey.Float64()
			average, _ := averageKey.Float64()
			ranked := RankedCandidate{Candidate: c, Rating: rating, AveragePercentile: average,
				FloorPercentile: float64(100*p[1]) / float64(d), CeilingPercentile: float64(100*p[2]) / float64(d),
				Fallback: c.Games < 3, ratingKey: ratingKey, averageKey: averageKey}
			result.ByPosition[key.Position] = append(result.ByPosition[key.Position], ranked)
		}
	}
	for _, group := range result.ByPosition {
		slices.SortFunc(group, compareRank)
		for i := range group {
			group[i].OverallRank = i + 1
			c := group[i]
			k := TeamRole{c.Season, c.Franchise, c.Position}
			result.ByTeam[k] = append(result.ByTeam[k], c)
		}
	}
	for _, group := range result.ByTeam {
		slices.SortFunc(group, func(a, b RankedCandidate) int {
			if a.Fallback != b.Fallback {
				if a.Fallback {
					return 1
				}
				return -1
			}
			return compareRank(a, b)
		})
	}
	slices.SortFunc(result.NoComparison, func(a, b SeasonRole) int {
		if a.Season != b.Season {
			return cmp.Compare(a.Season, b.Season)
		}
		return cmp.Compare(a.Position, b.Position)
	})
	return result, nil
}

func measures(c Candidate) [3]float64 { return [3]float64{c.Average, c.Floor, c.Ceiling} }
func exactMeasures(c Candidate) [3]*big.Rat {
	if c.exact[0] != nil {
		return c.exact
	}
	var exact [3]*big.Rat
	for i, value := range measures(c) {
		exact[i] = new(big.Rat).SetFloat64(value)
	}
	return exact
}

func shrink(value, prior *big.Rat, games int) *big.Rat {
	n := big.NewRat(int64(games), 1)
	four := big.NewRat(4, 1)
	v := new(big.Rat).Mul(value, n)
	v.Add(v, new(big.Rat).Mul(prior, four))
	return v.Quo(v, n.Add(n, four))
}

// A hypothetical observation between two cohort members receives the halfway
// percentile. Tied observations receive the midpoint of their occupied ranks.
func percentileRank(sorted []*big.Rat, value *big.Rat) (numerator, denominator int64) {
	n := len(sorted)
	if n == 1 {
		return 1, 2
	}
	lo := sort.Search(n, func(i int) bool { return sorted[i].Cmp(value) >= 0 })
	hi := sort.Search(n, func(i int) bool { return sorted[i].Cmp(value) > 0 })
	d := 2 * int64(n-1)
	return max(0, min(d, int64(lo)+int64(hi)-1)), d
}

func compareRank(a, b RankedCandidate) int {
	if a.ratingKey != nil && b.ratingKey != nil {
		if d := b.ratingKey.Cmp(a.ratingKey); d != 0 {
			return d
		}
		if d := b.averageKey.Cmp(a.averageKey); d != 0 {
			return d
		}
	}
	if d := cmp.Compare(b.Games, a.Games); d != 0 {
		return d
	}
	if d := cmp.Compare(a.Franchise, b.Franchise); d != 0 {
		return d
	}
	if d := cmp.Compare(a.Season, b.Season); d != 0 {
		return d
	}
	return cmp.Compare(a.ID, b.ID)
}
