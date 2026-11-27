package draft

import (
	"errors"
	"slices"

	"github.com/gioperalto/17-0/internal/catalog"
)

type RerollControl uint8

const (
	FranchiseTeam RerollControl = iota
	FranchiseYear
	PlayerTeam
	PlayerYear
	rerollCount
)

var (
	ErrInvalidReroll       = errors.New("invalid reroll control or draft state")
	ErrRerollUsed          = errors.New("reroll already used")
	ErrFranchiseLocked     = errors.New("franchise rerolls lock after your first pick")
	ErrNoRerollAlternative = errors.New("no eligible alternative for this reroll")
)

// RerollBudget records successful uses across the entire draft.
type RerollBudget uint8

func (b RerollBudget) Used(control RerollControl) bool {
	return control < rerollCount && b&(1<<control) != 0
}

func (s State) FranchiseLocked() bool {
	return slices.ContainsFunc(s.Roster[:], func(p Selection) bool { return p.ID != "" })
}

// Reroll changes just the requested axis. Errors do not spend the budget.
func (e *Engine) Reroll(s State, control RerollControl) (State, error) {
	if control >= rerollCount || !slices.Contains(e.keys, s.Franchise) {
		return s, ErrInvalidReroll
	}
	franchise := control == FranchiseTeam || control == FranchiseYear
	current := s.Draw
	if franchise {
		if s.FranchiseLocked() {
			return s, ErrFranchiseLocked
		}
		current = s.Franchise
	}
	if !slices.Contains(e.keys, current) {
		return s, ErrInvalidReroll
	}
	if s.Rerolls.Used(control) {
		return s, ErrRerollUsed
	}

	year := control == FranchiseYear || control == PlayerYear
	var alternatives []catalog.TeamKey
	for _, key := range e.keys {
		if year {
			if key.Franchise != current.Franchise || key.Season == current.Season {
				continue
			}
		} else if key.Season != current.Season || key.Franchise == current.Franchise {
			continue
		}
		if franchise || e.hasOpenCandidate(s, key) {
			alternatives = append(alternatives, key)
		}
	}
	if len(alternatives) == 0 {
		return s, ErrNoRerollAlternative
	}
	selected, err := e.sample(alternatives)
	if err != nil {
		return s, err
	}
	if franchise {
		s.Franchise = selected
	} else {
		s.Draw = selected
	}
	s.Rerolls |= 1 << control
	return s, nil
}
