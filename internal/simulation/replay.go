// Package simulation evaluates fictional NFL seasons without choosing model weights.
package simulation

import "fmt"

const Games = 17

// Recovery is a replay of the same game with just the named player available.
type Recovery struct {
	PlayerID  string
	WinChance float64
}

// GameInput contains model-supplied probabilities and an outcome draw in [0,1).
type GameInput struct {
	WinChance, Draw float64
	Recovery        []Recovery
}

type GameResult struct {
	EnteringWins, EnteringLosses int
	Won                          bool
	// Opponent and Venue are filled by the runner that supplied the matchup.
	Opponent, Venue string
	Absent          []string
	// CostWin identifies players whose individual return would flip this loss.
	CostWin []string
}

type Season struct {
	Wins, Losses int
	FirstLoss    int // One-based game number; zero if unbeaten.
	Games        [Games]GameResult
}

// Replay applies one draw per game, reusing that same draw for each individual
// recovery. A player gets no causal attribution unless their return flips a loss.
func Replay(inputs [Games]GameInput) (Season, error) {
	var season Season
	for i, input := range inputs {
		if err := season.applyGame(i, input); err != nil {
			return Season{}, err
		}
	}
	return season, nil
}

func (season *Season) applyGame(i int, input GameInput) error {
	if !probability(input.WinChance) || !(input.Draw >= 0 && input.Draw < 1) {
		return fmt.Errorf("game %d: invalid win chance or draw", i+1)
	}
	game := GameResult{EnteringWins: season.Wins, EnteringLosses: season.Losses, Won: input.Draw < input.WinChance}
	seen := make(map[string]bool, len(input.Recovery))
	for _, recovery := range input.Recovery {
		if recovery.PlayerID == "" || seen[recovery.PlayerID] || !probability(recovery.WinChance) || recovery.WinChance < input.WinChance {
			return fmt.Errorf("game %d: invalid individual recovery", i+1)
		}
		seen[recovery.PlayerID] = true
		game.Absent = append(game.Absent, recovery.PlayerID)
		if !game.Won && input.Draw < recovery.WinChance {
			game.CostWin = append(game.CostWin, recovery.PlayerID)
		}
	}
	if game.Won {
		season.Wins++
	} else {
		season.Losses++
		if season.FirstLoss == 0 {
			season.FirstLoss = i + 1
		}
	}
	season.Games[i] = game
	return nil
}

func probability(p float64) bool { return p >= 0 && p <= 1 }
