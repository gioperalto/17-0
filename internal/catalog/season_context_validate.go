package catalog

import (
	"fmt"
	"strings"

	"github.com/gioperalto/17-0/internal/nfldata"
)

// A pointer distinguishes an observed zero margin from an omitted/null field.
type opponentContextWire struct {
	OpponentContext
	Margin *int64 `json:"point_differential"`
}

type seasonContextRowWire struct {
	SeasonContext
	Slots   []opponentContextWire   `json:"opponents"`
	Ratings *seasonRatingInputsWire `json:"rating_inputs"`
}

type seasonRatingInputsWire struct {
	Ownership          *float64 `json:"ownership"`
	Coaching           *float64 `json:"coaching"`
	OwnershipEstimated *bool    `json:"ownership_estimated"`
	CoachingEstimated  *bool    `json:"coaching_estimated"`
}

func validateContextRatings(version int, w *seasonRatingInputsWire) (*SeasonRatingInputs, error) {
	if version == 1 {
		if w != nil {
			return nil, fmt.Errorf("rating inputs require version 2")
		}
		return nil, nil
	}
	validScore := func(p *float64) bool { return p != nil && *p >= 0 && *p <= 100 }
	if w == nil || !validScore(w.Ownership) || !validScore(w.Coaching) || w.OwnershipEstimated == nil || w.CoachingEstimated == nil {
		return nil, fmt.Errorf("missing or invalid rating inputs")
	}
	return &SeasonRatingInputs{Ownership: *w.Ownership, Coaching: *w.Coaching, OwnershipEstimated: *w.OwnershipEstimated, CoachingEstimated: *w.CoachingEstimated}, nil
}

type seasonContextWire struct {
	Version int                    `json:"version"`
	Seasons []seasonContextRowWire `json:"seasons"`
}

func canonicalContextFranchise(season int, code string) bool {
	identity, err := nfldata.ResolveTeam(season, code)
	return err == nil && identity.Franchise == code
}

func validateContextSlots(key TeamKey, slots []opponentContextWire, margins map[TeamKey]int64) ([]OpponentContext, error) {
	if len(slots) != 17 {
		return nil, fmt.Errorf("expected 17 opponent slots, got %d", len(slots))
	}
	const (
		home = 1 << iota
		away
		undesignated
	)
	seen := make(map[string]int)
	out := make([]OpponentContext, 0, len(slots))
	for _, wire := range slots {
		slot := wire.OpponentContext
		if slot.Opponent == key.Franchise || !canonicalContextFranchise(key.Season, slot.Opponent) {
			return nil, fmt.Errorf("invalid opponent %q", slot.Opponent)
		}
		var side int
		switch slot.Designation {
		case "home":
			side = home
		case "away":
			side = away
		case "":
			side = undesignated
		default:
			return nil, fmt.Errorf("invalid designation %q for %s", slot.Designation, slot.Opponent)
		}
		if seen[slot.Opponent]&side != 0 {
			return nil, fmt.Errorf("duplicate slot for %s (%q)", slot.Opponent, slot.Designation)
		}
		seen[slot.Opponent] |= side
		opp := TeamKey{key.Season, slot.Opponent}
		if want := expectedCompletedGames(OpponentContextKey(opp)); slot.CompletedGames != want {
			return nil, fmt.Errorf("opponent %s: %d completed games, want %d", slot.Opponent, slot.CompletedGames, want)
		}
		if wire.Margin == nil {
			return nil, fmt.Errorf("missing point differential for %s", slot.Opponent)
		}
		slot.PointDifferential = *wire.Margin
		if previous, exists := margins[opp]; exists && previous != slot.PointDifferential {
			return nil, fmt.Errorf("inconsistent margin for %s", slot.Opponent)
		}
		margins[opp] = slot.PointDifferential
		out = append(out, slot)
	}
	pairs := 0
	for _, sides := range seen {
		switch sides {
		case home | away:
			pairs++
		case undesignated:
		default:
			return nil, fmt.Errorf("incomplete home/away pair or mixed designations")
		}
	}
	if pairs != 3 {
		return nil, fmt.Errorf("expected three home/away pairs, got %d", pairs)
	}
	return out, nil
}

func validateContextLeadership(row SeasonContext) error {
	maxWeek := 17
	if row.Season >= 2021 {
		maxWeek = 18
	}
	for _, role := range []struct {
		name   string
		stints []LeadershipStint
	}{
		{"owners", row.Leadership.Owners},
		{"personnel", row.Leadership.Personnel},
		{"coaches", row.Leadership.Coaches},
	} {
		last, games := 0, 0
		for j, stint := range role.stints {
			if stint.FirstWeek <= last || stint.LastWeek < stint.FirstWeek || stint.LastWeek > maxWeek ||
				stint.Games < 1 || stint.Games > stint.LastWeek-stint.FirstWeek+1 ||
				(stint.Games == 1 && stint.LastWeek != stint.FirstWeek) {
				return fmt.Errorf("invalid %s stint %d weeks or games", role.name, j+1)
			}
			if !validContextStintEvidence(role.name, stint) {
				return fmt.Errorf("invalid %s stint evidence at stint %d", role.name, j+1)
			}
			last = stint.LastWeek
			games += stint.Games
		}
		if games != row.CompletedGames {
			return fmt.Errorf("%s covers %d played games, want %d", role.name, games, row.CompletedGames)
		}
	}
	return nil
}

func validContextStintEvidence(role string, stint LeadershipStint) bool {
	name, title, source := stint.Name, stint.Title, stint.Source
	if strings.TrimSpace(name) != name || strings.TrimSpace(title) != title || strings.TrimSpace(source) != source {
		return false
	}
	if name == "" {
		return title == "" && source == "" && !stint.Interim
	}
	if role == "coaches" {
		return title == "" && stint.Interim == (source != "")
	}
	return !stint.Interim && title != "" && source != ""
}
