package simulation

import (
	"fmt"
	"math"
)

// RatedPlayer is a drafted player or unit with a rating on the 0–100 scale.
type RatedPlayer struct {
	ID     string
	Role   string
	Rating float64
}

// Matchup describes an opponent and physical site in fictional game order.
// OpponentMargin is historical points scored minus points allowed per completed
// game, not the season total. Zero represents a league-average opponent.
type Matchup struct {
	OpponentMargin float64
	Field          Field
}

// NewWinModel prepares deterministic win probabilities for the supplied slate.
// Ownership and coaching use the 0–100 scale. The returned model treats
// absent IDs as a set and returns NaN for an unknown ID or an out-of-range game
// so that invalid inputs fail replay rather than silently changing an outcome.
func NewWinModel(roster []RatedPlayer, ownership, coaching float64, matchups [Games]Matchup) (WinModel, error) {
	if len(roster) == 0 {
		return nil, fmt.Errorf("empty simulation roster")
	}
	if !(ownership >= 0 && ownership <= 100) || !(coaching >= 0 && coaching <= 100) {
		return nil, fmt.Errorf("ownership and coaching must be in [0, 100]")
	}
	var sum float64
	penaltyByID := make(map[string]int, len(roster))
	for _, player := range roster {
		if player.ID == "" {
			return nil, fmt.Errorf("missing simulation player ID")
		}
		if _, exists := penaltyByID[player.ID]; exists {
			return nil, fmt.Errorf("duplicate simulation player ID %q", player.ID)
		}
		penalty := absencePenalty(player.Role)
		if penalty == 0 {
			return nil, fmt.Errorf("player %q: unknown role %q", player.ID, player.Role)
		}
		if !(player.Rating >= 0 && player.Rating <= 100) {
			return nil, fmt.Errorf("player %q: rating must be in [0, 100]", player.ID)
		}
		sum += player.Rating
		penaltyByID[player.ID] = penalty
	}
	// Provisional: ownership acts only through coaching, moving it by up to
	// 10 effective points in either direction. Don't clamp the effective value:
	// that would erase ownership's influence at the coaching endpoints.
	effectiveCoaching := coaching + 0.20*(ownership-50)
	coachingLogOdds := EliteAverageCoachingLogOdds
	if effectiveCoaching < 50 {
		coachingLogOdds += (effectiveCoaching - 50) / 30 * (EliteAverageCoachingLogOdds - EliteWeakerCoachingLogOdds)
	} else {
		coachingLogOdds += (effectiveCoaching - 50) / 30 * (EliteStrongCoachingLogOdds - EliteAverageCoachingLogOdds)
	}
	// Provisional: each roster mean point shifts log odds by 0.04 relative to
	// the healthy elite reference (95). This is not the displayed draft rating.
	baseline := coachingLogOdds + 0.04*(sum/float64(len(roster))-95)
	var logOdds [Games]float64
	for i, matchup := range matchups {
		field, ok := matchup.Field.logOdds()
		if !ok {
			return nil, fmt.Errorf("game %d: invalid physical field %d", i+1, matchup.Field)
		}
		if math.IsNaN(matchup.OpponentMargin) || math.IsInf(matchup.OpponentMargin, 0) {
			return nil, fmt.Errorf("game %d: opponent margin must be finite", i+1)
		}
		// Provisional: each point per game of opponent margin costs 0.12 log odds.
		logOdds[i] = baseline + field - 0.12*matchup.OpponentMargin
	}
	return func(game int, absent []string) float64 {
		if game < 1 || game > Games {
			return math.NaN()
		}
		// Integer hundredths make the result independent of absence order.
		var penalty int
		seen := make(map[string]bool, len(absent))
		for _, id := range absent {
			if !seen[id] {
				cost, ok := penaltyByID[id]
				if !ok {
					return math.NaN()
				}
				penalty += cost
				seen[id] = true
			}
		}
		return 1 / (1 + math.Exp(float64(penalty)/100-logOdds[game-1]))
	}, nil
}

// absencePenalty is a provisional starter-to-replacement cost in hundredths
// of log odds. It changes only game odds, not player ratings or absence risk.
func absencePenalty(role string) int {
	switch role {
	case "QB":
		return 55
	case "D/ST":
		return 35
	case "WR", "RB":
		return 25
	case "TE":
		return 18
	case "K":
		return 10
	default:
		return 0
	}
}
