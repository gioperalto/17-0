package draft

import (
	"errors"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
)

type rerollSource struct {
	fixture
	keys []catalog.TeamKey
}

func (s rerollSource) Keys() []catalog.TeamKey { return s.keys }

func rerollFixture(t *testing.T) (*Engine, State) {
	t.Helper()
	f := rerollSource{fixture: fixture{}}
	for _, year := range []int{2002, 2003} {
		for _, team := range []string{"KC", "BUF"} {
			key := catalog.TeamKey{Season: year, Franchise: team}
			f.keys = append(f.keys, key)
			f.fixture[key] = map[string][]catalog.Candidate{"QB": players("qb"), "RB": players("rb")}
		}
	}
	e, err := New(f, func(int) int { return 0 })
	if err != nil {
		t.Fatal(err)
	}
	s, err := e.Start()
	if err != nil {
		t.Fatal(err)
	}
	return e, s
}

func TestRerollEachControlChangesOnlyItsAxisOnce(t *testing.T) {
	e, s := rerollFixture(t)
	for _, tc := range []struct {
		control   RerollControl
		franchise bool
		year      bool
	}{
		{FranchiseTeam, true, false}, {PlayerYear, false, true}, {FranchiseYear, true, true}, {PlayerTeam, false, false},
	} {
		next, err := e.Reroll(s, tc.control)
		if err != nil {
			t.Fatal(err)
		}
		a, b := s.Draw, next.Draw
		unchanged := s.Franchise == next.Franchise
		if tc.franchise {
			a, b = s.Franchise, next.Franchise
			unchanged = s.Draw == next.Draw
		}
		if !unchanged || (a.Season != b.Season) != tc.year || (a.Franchise != b.Franchise) == tc.year || next.Roster != s.Roster {
			t.Fatalf("control %v changed the wrong fields: %+v -> %+v", tc.control, s, next)
		}
		if again, err := e.Reroll(next, tc.control); !errors.Is(err, ErrRerollUsed) || again != next {
			t.Fatalf("repeat control %v: %+v, %v", tc.control, again, err)
		}
		s = next
	}
	fresh, err := e.Start()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Reroll(fresh, FranchiseTeam); err != nil {
		t.Fatalf("new draft did not reset budget: %v", err)
	}
}

func TestFirstPickLocksFranchiseButPreservesPlayerBudget(t *testing.T) {
	e, s := rerollFixture(t)
	s, err := e.Reroll(s, PlayerTeam)
	if err != nil {
		t.Fatal(err)
	}
	if s, err = e.Pick(s, QB); err != nil {
		t.Fatal(err)
	}
	for _, c := range []RerollControl{FranchiseTeam, FranchiseYear} {
		if next, err := e.Reroll(s, c); !errors.Is(err, ErrFranchiseLocked) || next != s {
			t.Fatalf("franchise lock: %+v, %v", next, err)
		}
	}
	if _, err = e.Reroll(s, PlayerTeam); !errors.Is(err, ErrRerollUsed) {
		t.Fatalf("spent budget: %v", err)
	}
	if _, err = e.Reroll(s, PlayerYear); err != nil {
		t.Fatalf("unused budget: %v", err)
	}
}

func TestRerollWithoutPlayableAlternativePreservesState(t *testing.T) {
	e, s := rerollFixture(t)
	// None of the alternative team draws offer a non-duplicate player now.
	s.Roster[QB] = Selection{Draw: s.Draw, ID: "qb"}
	s.Roster[TE] = Selection{Draw: s.Draw, ID: "rb"}
	if next, err := e.Reroll(s, PlayerTeam); !errors.Is(err, ErrNoRerollAlternative) || next != s {
		t.Fatalf("empty reroll: %+v, %v", next, err)
	}
	s.Roster[TE] = Selection{}
	if _, err := e.Reroll(s, PlayerTeam); err != nil {
		t.Fatalf("failed reroll spent budget: %v", err)
	}
}
