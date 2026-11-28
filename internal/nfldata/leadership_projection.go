package nfldata

import (
	"fmt"
	"math"
	"math/big"
	"slices"
)

const (
	leadershipLookback     = 3
	leadershipNeutralGames = 16
)

// LeadershipSideEvidence records the prior sample used to score a played side.
// Some prior games may contribute to multiple current sides in the same stint.
type LeadershipSideEvidence struct {
	GameID            string
	PriorGames        int
	PriorDifferential int64
}

// LeadershipRoleProjection is the equal-weight mean of the played-side scores.
type LeadershipRoleProjection struct {
	Score float64
	// Estimated is true if any contributing side has fewer than 16 prior games.
	Estimated bool
	Sides     []LeadershipSideEvidence
}

// FranchiseLeadershipProjection holds provisional display scores, not causal
// estimates, predictive ratings, or simulator inputs.
type FranchiseLeadershipProjection struct {
	Ownership, Coaching LeadershipRoleProjection
}

// ProjectLeadership averages scores over the franchise's completed regular-season
// sides. The prior sample comes from up to three earlier seasons on the same
// franchise, matching the exact owning term or a continuous coaching stint.
// Each side's differential is shrunk with 16 neutral games; no match scores 50.
// It reports an error for an unknown or unplayed franchise-season, or if a prior
// differential total cannot be represented as an int64.
func (i *LeadershipIndex) ProjectLeadership(season int, code string) (FranchiseLeadershipProjection, error) {
	current, ok := i.Lookup(season, code)
	if !ok || len(current.Played) == 0 {
		return FranchiseLeadershipProjection{}, fmt.Errorf("no played leadership games for %s %d", code, season)
	}
	sortByPlayedDate(current.Played)
	opening := current.Played[0]
	coachSample, err := i.priorCoaching(opening)
	if err != nil {
		return FranchiseLeadershipProjection{}, err
	}
	var out FranchiseLeadershipProjection
	stillOpening := true
	for _, game := range current.Played {
		var sample leadershipSample
		if game.Owner.Name != "" {
			for year := season - leadershipLookback; year < season; year++ {
				for _, prior := range i.teams[teamSeason{year, current.Team.Franchise}].Played {
					if prior.Owner == game.Owner {
						sample.add(prior)
					}
				}
			}
		}
		evidence, err := sample.evidence(game.GameID)
		if err != nil {
			return FranchiseLeadershipProjection{}, err
		}
		out.Ownership.add(evidence)
		stillOpening = stillOpening && sameRegularCoach(opening, game)
		coaching := LeadershipSideEvidence{GameID: game.GameID}
		if stillOpening {
			coaching = coachSample
			coaching.GameID = game.GameID
		}
		out.Coaching.add(coaching)
	}
	out.Ownership.Score /= float64(len(current.Played))
	out.Coaching.Score /= float64(len(current.Played))
	return out, nil
}

// The feed supplies coach labels, not permanent appointment IDs. Only the
// opening stint can continue from prior seasons, and only over consecutive
// observed sides with the same known regular coach. Missing seasons and
// unassigned or different played sides break continuity; byes do not. An
// interim source URL alone cannot establish the same appointment across years.
func (i *LeadershipIndex) priorCoaching(opening LeadershipGame) (LeadershipSideEvidence, error) {
	if opening.Coach == "" || opening.InterimSource != "" {
		return LeadershipSideEvidence{GameID: opening.GameID}, nil
	}
	var sample leadershipSample
	for year := opening.Season - 1; year >= opening.Season-leadershipLookback; year-- {
		games := slices.Clone(i.teams[teamSeason{year, opening.Team.Franchise}].Played)
		if len(games) == 0 {
			break
		}
		sortByPlayedDate(games)
		for j := len(games) - 1; j >= 0; j-- {
			if !sameRegularCoach(opening, games[j]) {
				return sample.evidence(opening.GameID)
			}
			sample.add(games[j])
		}
	}
	return sample.evidence(opening.GameID)
}

func sameRegularCoach(a, b LeadershipGame) bool {
	return a.Coach != "" && a.Coach == b.Coach && a.InterimSource == "" && b.InterimSource == ""
}

func sortByPlayedDate(games []LeadershipGame) {
	slices.SortStableFunc(games, func(a, b LeadershipGame) int { return a.Date.Compare(b.Date) })
}

// Keep the running sum exact: later games can cancel an out-of-range subtotal.
type leadershipSample struct {
	games        int
	differential big.Int
}

func (s *leadershipSample) add(prior LeadershipGame) {
	var delta big.Int
	// Schedule scores are nonnegative, so each game's difference fits int64.
	delta.SetInt64(int64(prior.PointsFor) - int64(prior.PointsAgainst))
	s.differential.Add(&s.differential, &delta)
	s.games++
}

func (s *leadershipSample) evidence(gameID string) (LeadershipSideEvidence, error) {
	if !s.differential.IsInt64() {
		return LeadershipSideEvidence{}, fmt.Errorf("prior point differential overflow for %s", gameID)
	}
	return LeadershipSideEvidence{GameID: gameID, PriorGames: s.games, PriorDifferential: s.differential.Int64()}, nil
}

func (p *LeadershipRoleProjection) add(side LeadershipSideEvidence) {
	p.Sides = append(p.Sides, side)
	p.Estimated = p.Estimated || side.PriorGames < leadershipNeutralGames
	p.Score += 50 + 50*math.Tanh(float64(side.PriorDifferential)/(14*(float64(side.PriorGames)+leadershipNeutralGames)))
}
