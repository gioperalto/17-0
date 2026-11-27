package nfldata

import (
	"fmt"
	"slices"
)

// OpponentSlot is a matchup without a week or result. Venue is set for
// divisional games only; the caller schedules the remaining sites separately.
type OpponentSlot struct{ Opponent, Venue string }

// ModernOpponentPlan applies the NFL 17-game opponent rule using published
// preceding-season ranks. It requires the prior two years of rotation context
// and does not choose a fallback for pre-realignment inputs.
func ModernOpponentPlan(year int, franchise string, rotations map[int]map[string]Rotation, standings map[int]map[string]DivisionStanding) ([]OpponentSlot, error) {
	team, err := ResolveTeam(year, franchise)
	if err != nil {
		return nil, err
	}
	franchise = team.Franchise
	season, prior := rotations[year], standings[year-1]
	current, ok := season[franchise]
	extra, hasExtra := rotations[year-2][franchise]
	place, ranked := prior[franchise]
	if !ok || !hasExtra || !ranked || place.Rank < 1 || place.Rank > 4 {
		return nil, fmt.Errorf("%d %s: missing rotation or prior rank", year, franchise)
	}
	var plan []OpponentSlot
	seen := map[string]bool{franchise: true}
	groups := map[[4]string]bool{}
	for _, rival := range current.Division {
		if rival == franchise {
			continue
		}
		if rival == "" || seen[rival] {
			return nil, fmt.Errorf("invalid divisional rival %q", rival)
		}
		seen[rival] = true
		plan = append(plan, OpponentSlot{rival, "home"}, OpponentSlot{rival, "away"})
	}
	if len(plan) != 6 {
		return nil, fmt.Errorf("invalid home division")
	}
	for _, group := range [][4]string{current.SameConference, current.OtherConference} {
		for _, opp := range group {
			if opp == "" || seen[opp] {
				return nil, fmt.Errorf("invalid rotation opponent %q", opp)
			}
			seen[opp] = true
			plan = append(plan, OpponentSlot{Opponent: opp})
		}
	}
	samePlace := func(group [4]string) error {
		chosen := ""
		for _, opp := range group {
			r, ok := prior[opp]
			if !ok || r.Rank < 1 || r.Rank > 4 {
				return fmt.Errorf("%d %s: missing or invalid prior rank for %s", year, franchise, opp)
			}
			if r.Rank == place.Rank {
				if chosen != "" {
					return fmt.Errorf("duplicate same-place rank")
				}
				chosen = opp
			}
		}
		if chosen == "" || seen[chosen] {
			return fmt.Errorf("invalid same-place opponent %q", chosen)
		}
		seen[chosen] = true
		plan = append(plan, OpponentSlot{Opponent: chosen})
		return nil
	}
	var remaining [][4]string
	for opp, r := range season {
		if inAFC(franchise) != inAFC(opp) || r.Division == current.Division || r.Division == current.SameConference || groups[r.Division] {
			continue
		}
		groups[r.Division] = true
		remaining = append(remaining, r.Division)
	}
	if len(remaining) != 2 || extra.OtherConference == current.OtherConference {
		return nil, fmt.Errorf("invalid same-place rotations")
	}
	slices.SortFunc(remaining, func(a, b [4]string) int { return slices.Compare(a[:], b[:]) })
	for _, group := range append(remaining, extra.OtherConference) {
		if err := samePlace(group); err != nil {
			return nil, err
		}
	}
	return plan, nil
}
