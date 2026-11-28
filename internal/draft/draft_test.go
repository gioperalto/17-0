package draft

import (
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
)

type fixture map[catalog.TeamKey]map[string][]catalog.Candidate

func (f fixture) Keys() []catalog.TeamKey {
	return []catalog.TeamKey{{Season: 2000, Franchise: "KC"}, {Season: 2002, Franchise: "KC"}, {Season: 2003, Franchise: "BUF"}}
}
func (f fixture) Candidates(k catalog.TeamKey, role string) []catalog.Candidate { return f[k][role] }
func players(ids ...string) []catalog.Candidate {
	var out []catalog.Candidate
	for _, id := range ids {
		out = append(out, catalog.Candidate{ID: id})
	}
	return out
}
func testEngine(t *testing.T) *Engine {
	t.Helper()
	f := fixture{
		{Season: 2000, Franchise: "KC"}:  {"QB": players("old-qb")},
		{Season: 2002, Franchise: "KC"}:  {"QB": players("qb"), "RB": players("rb"), "WR": players("wr-a", "wr-b"), "TE": players("te"), "K": players("k"), "D/ST": players("dst")},
		{Season: 2003, Franchise: "BUF"}: {"WR": players("wr-a", "wr-c")},
	}
	first := true
	e, err := New(f, func(n int) int {
		if first {
			first = false
			return n - 1
		}
		return 0
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestIndependentFranchiseAndPlayerDrawsAndSevenPicks(t *testing.T) {
	e := testEngine(t)
	s, err := e.Start()
	if err != nil {
		t.Fatal(err)
	}
	if s.Franchise != (catalog.TeamKey{Season: 2003, Franchise: "BUF"}) || s.Draw != (catalog.TeamKey{Season: 2002, Franchise: "KC"}) {
		t.Fatalf("unexpected context: %+v", s)
	}
	for _, slot := range []Slot{WR2, WR1, QB, RB, TE, DST, K} {
		s, err = e.Pick(s, slot)
		if err != nil {
			t.Fatalf("slot %v: %v", slot, err)
		}
	}
	if !s.Complete() || s.Draw != (catalog.TeamKey{}) || s.Roster[WR2].ID != "wr-a" || s.Roster[WR1].ID != "wr-b" || s.Franchise.Season != 2003 {
		t.Fatalf("unexpected result: %+v", s)
	}
	if _, err := e.Pick(s, WR1); err == nil {
		t.Fatal("completed draft accepted a pick")
	}
}

func TestPickRejectsFilledAndSkipsDuplicateAcrossYears(t *testing.T) {
	e := testEngine(t)
	s, err := e.Start()
	if err != nil {
		t.Fatal(err)
	}
	s, err = e.Pick(s, WR1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.Pick(s, WR1); err == nil {
		t.Fatal("filled slot accepted")
	}
	s.Draw = catalog.TeamKey{Season: 2003, Franchise: "BUF"}
	if _, err = e.Pick(s, QB); err == nil {
		t.Fatal("accepted unavailable player")
	}
	next, err := e.Pick(s, WR2)
	if err != nil || next.Roster[WR2].ID != "wr-c" || s.Roster[WR2].ID != "" {
		t.Fatalf("duplicate or mutation: %+v %v", next, err)
	}
}

func TestExplicitPickRejectsAlreadyDraftedPlayerAcrossYears(t *testing.T) {
	e := testEngine(t)
	s, err := e.Start()
	if err != nil {
		t.Fatal(err)
	}
	s, err = e.Pick(s, WR1)
	if err != nil {
		t.Fatal(err)
	}
	s.Draw = catalog.TeamKey{Season: 2003, Franchise: "BUF"}
	if next, err := e.PickPlayer(s, WR2, "wr-a"); err == nil || next != s {
		t.Fatal("explicit selection must reject a duplicate even if it appears in the current draw")
	}
	if next, err := e.PickPlayer(s, WR2, "wr-b"); err == nil || next != s {
		t.Fatal("explicit selection must reject a candidate from the previous draw")
	}
	if next, err := e.PickPlayer(s, WR2, "wr-c"); err != nil || next.Roster[WR2].ID != "wr-c" {
		t.Fatalf("eligible player could not be selected: %+v, %v", next, err)
	}
}

func TestPickRejectsPre2002DrawEvenWhenCatalogHasCandidates(t *testing.T) {
	e := testEngine(t)
	s, err := e.Start()
	if err != nil {
		t.Fatal(err)
	}
	s.Draw = catalog.TeamKey{Season: 2000, Franchise: "KC"}
	if next, err := e.Pick(s, QB); err == nil || next != s {
		t.Fatalf("pre-2002 player draw accepted or mutated: %+v, %v", next, err)
	}
}
