package simulation

import (
	"fmt"
	"strings"
)

// Recap describes a completed Replay or Simulate result. It mentions at most
// one injury turning point, selected only from recorded individual flips.
func Recap(season Season, playerNames map[string]string) string {
	if season.FirstLoss == 0 {
		return fmt.Sprintf("Fictional simulation: a perfect %d–%d season.", season.Wins, season.Losses)
	}
	first := season.Games[season.FirstLoss-1]
	text := fmt.Sprintf("Fictional simulation: finished %d–%d. The first loss came in Game %d after entering %d–%d.",
		season.Wins, season.Losses, season.FirstLoss, first.EnteringWins, first.EnteringLosses)
	for i, game := range season.Games {
		if len(game.CostWin) == 0 {
			continue
		}
		name := strings.TrimSpace(playerNames[game.CostWin[0]])
		if name == "" {
			name = "an unavailable player"
		}
		return text + fmt.Sprintf(" In the model, having %s available would have flipped the Game %d loss to a win.", name, i+1)
	}
	return text
}
