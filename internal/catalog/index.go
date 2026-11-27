package catalog

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/gioperalto/17-0/internal/nfldata"
)

// MaxCandidateIDBytes bounds the IDs carried in draft continuation tokens.
// TestGameContinuationFitsBodyLimit covers worst-case encoding of this bound.
const MaxCandidateIDBytes = 128

// TeamKey identifies a draftable franchise-season by its canonical franchise.
type TeamKey struct {
	Season    int
	Franchise string
}

// Index owns a validated snapshot. Lookups return copies safe to modify.
type Index struct {
	keys  []TeamKey
	teams map[TeamKey]Team
}

// Keys returns the available franchise-seasons, ordered by season then franchise.
func (i *Index) Keys() []TeamKey { return slices.Clone(i.keys) }

// TeamName returns the historical name without copying the team's candidates.
func (i *Index) TeamName(key TeamKey) string { return i.teams[key].Name }

func (i *Index) Team(key TeamKey) (Team, bool) {
	t, ok := i.teams[key]
	if ok {
		t.Roles = make(map[string][]Candidate, len(roles))
		for _, role := range roles {
			t.Roles[role] = i.Candidates(key, role)
		}
	}
	return t, ok
}

// Candidates preserves the builder's order, including WR alternatives and
// short-sample fallbacks. An unknown key or role returns nil.
func (i *Index) Candidates(key TeamKey, role string) []Candidate {
	out := slices.Clone(i.teams[key].Roles[role])
	for j := range out {
		c := &out[j]
		if c.Rating != nil {
			rating := *c.Rating
			c.Rating = &rating
		}
		if c.Injury != nil {
			e := *c.Injury
			e.Statuses = maps.Clone(e.Statuses)
			c.Injury = &e
		}
	}
	return out
}

// buildIndex takes ownership of the decoded catalog after checking its draft
// invariants. It does not re-rank candidates or infer missing evidence.
func buildIndex(c Catalog) (*Index, error) {
	if c.Version != schemaVersion {
		return nil, fmt.Errorf("unsupported catalog version %d (want %d)", c.Version, schemaVersion)
	}
	if len(c.Teams) == 0 {
		return nil, fmt.Errorf("catalog has no teams")
	}
	idx := &Index{teams: make(map[TeamKey]Team, len(c.Teams))}
	for _, t := range c.Teams {
		key := TeamKey{t.Season, t.Franchise}
		identity, err := nfldata.ResolveTeam(t.Season, t.Franchise)
		if err != nil || t.Season > 9999 || identity.Franchise != t.Franchise || identity.Name != t.Name {
			return nil, fmt.Errorf("invalid team identity: %d %s %q", t.Season, t.Franchise, t.Name)
		}
		if _, exists := idx.teams[key]; exists {
			return nil, fmt.Errorf("duplicate team: %d %s", t.Season, t.Franchise)
		}
		if err := validateRoles(t); err != nil {
			return nil, fmt.Errorf("%d %s: %w", t.Season, t.Franchise, err)
		}
		idx.teams[key] = t
		idx.keys = append(idx.keys, key)
	}
	slices.SortFunc(idx.keys, func(a, b TeamKey) int {
		return cmp.Or(cmp.Compare(a.Season, b.Season), cmp.Compare(a.Franchise, b.Franchise))
	})
	return idx, nil
}

func validateRoles(t Team) error {
	for role := range t.Roles {
		if !slices.Contains(roles[:], role) {
			return fmt.Errorf("unknown role %q", role)
		}
	}
	maxGames := 16
	if t.Season >= 2021 && !(t.Season == 2022 && (t.Franchise == "BUF" || t.Franchise == "CIN")) {
		maxGames = 17
	}
	seen := make(map[string]bool)
	for _, role := range roles {
		group := t.Roles[role]
		needed := 1
		if role == "WR" {
			needed = 2
		}
		if len(group) < needed || (role == "D/ST" && len(group) != 1) {
			return fmt.Errorf("invalid %s role depth: %d", role, len(group))
		}
		for j, c := range group {
			if len(c.ID) > MaxCandidateIDBytes {
				return fmt.Errorf("%s candidate ID exceeds %d bytes", role, MaxCandidateIDBytes)
			}
			if seen[c.ID] {
				return fmt.Errorf("duplicate candidate %q", c.ID)
			}
			seen[c.ID] = true
			if strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.Name) == "" || (role == "D/ST") != strings.HasPrefix(c.ID, "D/ST:") || (role == "D/ST" && c.ID != "D/ST:"+t.Franchise) {
				return fmt.Errorf("invalid %s candidate identity %q", role, c.ID)
			}
			if c.Games < 1 || c.Games > maxGames || c.Floor > c.Ceiling {
				return fmt.Errorf("invalid %s summary for %q", role, c.ID)
			}
			if c.OverallRank < 0 || (c.OverallRank > 0) != (c.Rating != nil) || (c.Rating != nil && (*c.Rating < 0 || *c.Rating > 100)) || c.Fallback != (c.Games < 3) {
				return fmt.Errorf("invalid %s rating/rank/fallback for %q", role, c.ID)
			}
			if j > 0 {
				prev := group[j-1]
				if (prev.Fallback && !c.Fallback) || (prev.Rating == nil) != (c.Rating == nil) ||
					(prev.Fallback == c.Fallback && c.OverallRank > 0 && prev.OverallRank >= c.OverallRank) ||
					(c.Rating == nil && (prev.Games < c.Games || (prev.Games == c.Games && prev.ID > c.ID))) {
					return fmt.Errorf("invalid %s candidate order near %q", role, c.ID)
				}
			}
			if e := c.Injury; e != nil {
				if t.Season < 2009 || role == "D/ST" || !validInjury(e, c.Games, maxGames) {
					return fmt.Errorf("invalid %s injury evidence for %q", role, c.ID)
				}
			}
		}
	}
	return nil
}

func validInjury(e *InjuryEvidence, games, maxGames int) bool {
	if e.StatRows < games || e.StatRows > maxGames || e.Reports > maxGames || e.Conflicts < 0 || e.Reports < e.Conflicts {
		return false
	}
	remaining := e.Reports - e.Conflicts
	for status, n := range e.Statuses {
		if strings.TrimSpace(status) == "" || n < 1 || n > remaining {
			return false
		}
		remaining -= n
	}
	return true
}
