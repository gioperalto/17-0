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
		{Season: 2000, Franchise: "KC"}:  {"QB": players("qb"), "RB": players("rb"), "WR": players("wr-a", "wr-b"), "TE": players("te"), "K": players("k"), "D/ST": players("dst")},
		{Season: 2002, Franchise: "KC"}:  {"WR": players("wr-a", "wr-c")},
		{Season: 2003, Franchise: "BUF"}: {"WR": players("wr-d")},
	}
	e, err := New(f, func(n int) int { return 0 })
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
	if s.Franchise.Season != 2002 || s.Draw.Season != 2000 {
		t.Fatalf("unexpected context: %+v", s)
	}
	for _, slot := range []Slot{WR2, WR1, QB, RB, TE, DST, K} {
		s, err = e.Pick(s, slot)
		if err != nil {
			t.Fatalf("slot %v: %v", slot, err)
		}
	}
	if !s.Complete() || s.Draw != (catalog.TeamKey{}) || s.Roster[WR2].ID != "wr-a" || s.Roster[WR1].ID != "wr-b" || s.Franchise.Season != 2002 {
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
	s.Draw = catalog.TeamKey{Season: 2002, Franchise: "KC"}
	if _, err = e.Pick(s, QB); err == nil {
		t.Fatal("accepted unavailable player")
	}
	next, err := e.Pick(s, WR2)
	if err != nil || next.Roster[WR2].ID != "wr-c" || s.Roster[WR2].ID != "" {
		t.Fatalf("duplicate or mutation: %+v %v", next, err)
	}
}
