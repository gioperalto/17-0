package draft

import "github.com/gioperalto/17-0/internal/catalog"

// FranchiseOverall blends the three historical franchise scores. It does not
// choose a fallback for a missing component or represent a win probability.
func FranchiseOverall(ownership, talent, coaching float64) (float64, bool) {
	if !validFranchiseScore(ownership) || !validFranchiseScore(talent) || !validFranchiseScore(coaching) {
		return 0, false
	}
	return (20*ownership + 35*talent + 45*coaching) / 100, true
}

// FranchiseOverallDisplay maps the validated blend to the presentation scale.
// Fixed anchors keep scores stable across catalog updates: 37 is near the
// shipped pool's minimum and 78.5 near its 99th percentile. Do not use for odds.
func FranchiseOverallDisplay(raw float64) float64 {
	const floor, ceiling = 37.0, 78.5
	return 45 + 55*min(1, max(0, (raw-floor)/(ceiling-floor)))
}

// FranchiseTalent averages a historical team's seven distinct rated players,
// filling slots in draft order and respecting the catalog's candidate order.
// It does not use the user's drafted roster or injury evidence.
func FranchiseTalent(source Source, key catalog.TeamKey) (float64, bool) {
	var taken [slotCount]Selection
	var total float64
	for slot, role := range roles {
		for _, c := range source.Candidates(key, role) {
			if c.Rating == nil || !validFranchiseScore(*c.Rating) || eligible([]catalog.Candidate{c}, taken) == "" {
				continue
			}
			taken[slot] = Selection{ID: c.ID}
			total += *c.Rating
			break
		}
		if taken[slot].ID == "" {
			return 0, false
		}
	}
	return total / float64(slotCount), true
}

func validFranchiseScore(score float64) bool { return score >= 0 && score <= 100 }
