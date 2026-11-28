package simulation

import (
	"fmt"
	"slices"
	"strings"
)

// Recap describes a completed Replay or Simulate result from its event log.
func Recap(season Season, playerNames map[string]string) string {
	var story []string
	if season.FirstLoss == 0 {
		story = append(story, fmt.Sprintf("Fictional simulation: a perfect %d–%d season. The roster won all 17 games.", season.Wins, season.Losses))
	} else {
		first := season.Games[season.FirstLoss-1]
		story = append(story, fmt.Sprintf("Fictional simulation: finished %d–%d. The first loss came in Game %d after entering %d–%d.",
			season.Wins, season.Losses, season.FirstLoss, first.EnteringWins, first.EnteringLosses))
		start, end := longestStreak(season.Games)
		if end > start {
			outcome := "winning"
			if !season.Games[start].Won {
				outcome = "losing"
			}
			story[0] += fmt.Sprintf(" The longest streak was a %d-game %s run (Games %d–%d).", end-start+1, outcome, start+1, end+1)
		}
	}
	name := func(id string) string {
		if label := strings.TrimSpace(playerNames[id]); label != "" {
			return label
		}
		return "An unavailable player"
	}
	var spans, flips []string
	for i, game := range season.Games {
		for _, id := range game.Absent {
			if i > 0 && slices.Contains(season.Games[i-1].Absent, id) {
				continue
			}
			last := i
			for last+1 < Games && slices.Contains(season.Games[last+1].Absent, id) {
				last++
			}
			span := fmt.Sprintf("Game %d", i+1)
			if last > i {
				span = fmt.Sprintf("Games %d–%d", i+1, last+1)
			}
			text := fmt.Sprintf("%s missed %s with a simulated injury", name(id), span)
			if last+1 < Games {
				text += fmt.Sprintf(" and was available again in Game %d", last+2)
			} else {
				text += "; no return was recorded within the season"
			}
			spans = append(spans, text+".")
		}
		for _, id := range game.CostWin {
			flips = append(flips, fmt.Sprintf("Having %s available would have flipped the Game %d loss to a win.", name(id), i+1))
		}
	}
	if len(spans) > 0 {
		story = append(story, strings.Join(spans, " "))
		if len(flips) > 0 {
			story = append(story, "The model tested each absence individually, using the same game draw and keeping all other absences unchanged. "+strings.Join(flips, " "))
		} else if season.Losses > 0 {
			story = append(story, "No individual return would have flipped a loss when tested with the same game draw and all other absences unchanged.")
		}
	}
	return strings.Join(story, "\n\n")
}

func longestStreak(games [Games]GameResult) (start, end int) {
	from := 0
	for i := 1; i < len(games); i++ {
		if games[i].Won != games[i-1].Won {
			from = i
		}
		if i-from > end-start {
			start, end = from, i
		}
	}
	return start, end
}
