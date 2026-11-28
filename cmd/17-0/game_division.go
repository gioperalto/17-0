package main

import "github.com/gioperalto/17-0/internal/catalog"

type gameDivision struct {
	Name       string `json:"name"`
	Difficulty string `json:"difficulty,omitempty"`
}

// Stable franchise codes for the 2002 realignment used by the draft pool.
var divisions = [...]struct {
	name  string
	teams [4]string
}{
	{"AFC East", [4]string{"BUF", "MIA", "NE", "NYJ"}},
	{"AFC North", [4]string{"BAL", "CIN", "CLE", "PIT"}},
	{"AFC South", [4]string{"HOU", "IND", "JAX", "TEN"}},
	{"AFC West", [4]string{"DEN", "KC", "LAC", "LV"}},
	{"NFC East", [4]string{"DAL", "NYG", "PHI", "WAS"}},
	{"NFC North", [4]string{"CHI", "DET", "GB", "MIN"}},
	{"NFC South", [4]string{"ATL", "CAR", "NO", "TB"}},
	{"NFC West", [4]string{"ARI", "LA", "SEA", "SF"}},
}

func (api *gameAPI) division(key catalog.TeamKey, disclose bool) *gameDivision {
	if key.Season < 2002 {
		return nil
	}
	for _, div := range divisions {
		rivals := make(map[string]uint8, 3)
		member := false
		for _, team := range div.teams {
			if team == key.Franchise {
				member = true
			} else {
				rivals[team] = 0
			}
		}
		if !member {
			continue
		}
		result := &gameDivision{Name: div.name}
		if !disclose || api.seasonContext == nil {
			return result
		}
		row, ok := api.seasonContext.Lookup(key)
		if ok {
			result.Difficulty = divisionDifficulty(row.Opponents, rivals)
		}
		return result
	}
	return nil
}

// Use the same opponent strength input as the simulator, not a second odds
// adjustment. Each of the other three clubs appears twice in the slate.
func divisionDifficulty(opponents []catalog.OpponentContext, rivals map[string]uint8) string {
	var total float64
	var count int
	for _, opp := range opponents {
		if opp.Designation == "" {
			continue
		}
		seen, ok := rivals[opp.Opponent]
		var bit uint8
		switch opp.Designation {
		case "home":
			bit = 1
		case "away":
			bit = 2
		default:
			return ""
		}
		if !ok || seen&bit != 0 {
			return ""
		}
		margin, err := seasonOpponentMargin(opp)
		if err != nil {
			return ""
		}
		rivals[opp.Opponent] = seen | bit
		total += margin
		count++
	}
	if count != 6 {
		return ""
	}
	switch avg := total / float64(count); {
	case avg <= -2:
		return "easy"
	case avg >= 2:
		return "hard"
	default:
		return "balanced"
	}
}
