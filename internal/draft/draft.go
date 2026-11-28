// Package draft implements the seven-slot draft independently of HTTP and storage.
package draft

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/gioperalto/17-0/internal/catalog"
)

// FirstSeason is the first playable season for both independent draws.
const FirstSeason = 2002

type Slot uint8

const (
	QB Slot = iota
	RB
	WR1
	WR2
	TE
	DST
	K
	slotCount
)

var roles = [slotCount]string{"QB", "RB", "WR", "WR", "TE", "D/ST", "K"}

// Source exposes ordered candidates without coupling the engine to disk.
type Source interface {
	Keys() []catalog.TeamKey
	Candidates(catalog.TeamKey, string) []catalog.Candidate
}

type Selection struct {
	Draw catalog.TeamKey
	ID   string
}

type State struct {
	Franchise catalog.TeamKey
	Draw      catalog.TeamKey
	Roster    [slotCount]Selection
	Rerolls   RerollBudget
}

func (s State) Complete() bool {
	for _, p := range s.Roster {
		if p.ID == "" {
			return false
		}
	}
	return true
}

type Engine struct {
	source Source
	choose func(int) int
	keys   []catalog.TeamKey
}

// New accepts a bounded index chooser (nil uses rand/v2's concurrent-safe chooser).
func New(source Source, choose func(int) int) (*Engine, error) {
	if source == nil {
		return nil, fmt.Errorf("draft requires a catalog")
	}
	if choose == nil {
		choose = rand.IntN
	}
	e := &Engine{source: source, choose: choose}
	seen := map[catalog.TeamKey]bool{}
	for _, key := range source.Keys() {
		if seen[key] || key.Franchise == "" || key.Season < FirstSeason {
			continue
		}
		seen[key] = true
		e.keys = append(e.keys, key)
	}
	if len(e.keys) == 0 {
		return nil, fmt.Errorf("draft has no eligible franchise seasons")
	}
	return e, nil
}

func (e *Engine) Start() (State, error) {
	franchise, err := e.sample(e.keys)
	if err != nil {
		return State{}, err
	}
	s := State{Franchise: franchise}
	s.Draw, err = e.nextDraw(s)
	if err != nil {
		return State{}, err
	}
	return s, nil
}

func (e *Engine) sample(keys []catalog.TeamKey) (catalog.TeamKey, error) {
	if len(keys) == 0 {
		return catalog.TeamKey{}, fmt.Errorf("no eligible team-year draw")
	}
	at := e.choose(len(keys))
	if at < 0 || at >= len(keys) {
		return catalog.TeamKey{}, fmt.Errorf("invalid draw index")
	}
	return keys[at], nil
}

func eligible(candidates []catalog.Candidate, taken [slotCount]Selection) string {
	for _, c := range candidates {
		if c.ID == "" {
			continue
		}
		if !slices.ContainsFunc(taken[:], func(p Selection) bool { return p.ID == c.ID }) {
			return c.ID
		}
	}
	return ""
}

func (e *Engine) nextDraw(s State) (catalog.TeamKey, error) {
	// Most catalog draws are playable. Sample fast first, then fall back to a
	// uniformly sampled filtered pool; never offer a draw with no legal slots.
	for range 3 {
		k, err := e.sample(e.keys)
		if err != nil {
			return k, err
		}
		if e.hasOpenCandidate(s, k) {
			return k, nil
		}
	}
	var allowed []catalog.TeamKey
	for _, k := range e.keys {
		if e.hasOpenCandidate(s, k) {
			allowed = append(allowed, k)
		}
	}
	return e.sample(allowed)
}

func (e *Engine) hasOpenCandidate(s State, k catalog.TeamKey) bool {
	for slot, role := range roles {
		if s.Roster[slot].ID == "" && eligible(e.source.Candidates(k, role), s.Roster) != "" {
			return true
		}
	}
	return false
}

// Pick selects by role using the catalog's order and stable player IDs. On an
// error the previous state is returned unchanged for an explicit retry.
func (e *Engine) Pick(s State, slot Slot) (State, error) {
	return e.pick(s, slot, "")
}

// PickPlayer locks a named candidate from the current draw in the specified slot.
func (e *Engine) PickPlayer(s State, slot Slot, id string) (State, error) {
	if id == "" {
		return s, fmt.Errorf("missing player ID")
	}
	return e.pick(s, slot, id)
}

func (e *Engine) pick(s State, slot Slot, selected string) (State, error) {
	if slot >= slotCount || s.Roster[slot].ID != "" || !slices.Contains(e.keys, s.Franchise) || !slices.Contains(e.keys, s.Draw) {
		return s, fmt.Errorf("slot or draft state is not eligible")
	}
	candidates := e.source.Candidates(s.Draw, roles[slot])
	if selected != "" {
		at := slices.IndexFunc(candidates, func(c catalog.Candidate) bool { return c.ID == selected })
		if at < 0 {
			return s, fmt.Errorf("player is not in the current draw for this slot")
		}
		candidates = candidates[at : at+1]
	}
	id := eligible(candidates, s.Roster)
	if id == "" {
		return s, fmt.Errorf("no available player for this slot")
	}
	next := s
	next.Roster[slot] = Selection{Draw: s.Draw, ID: id}
	next.Draw = catalog.TeamKey{}
	if !next.Complete() {
		draw, err := e.nextDraw(next)
		if err != nil {
			return s, err
		}
		next.Draw = draw
	}
	return next, nil
}
