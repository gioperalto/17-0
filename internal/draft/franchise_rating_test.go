package draft

import (
	"math"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
)

func TestFranchiseOverallApprovedWeights(t *testing.T) {
	for _, tc := range []struct{ owner, talent, coach, want float64 }{
		{100, 0, 0, 20}, {0, 100, 0, 35}, {0, 0, 100, 45},
		{100, 100, 100, 100}, {50, 50, 50, 50}, {40, 80, 90, 76.5},
	} {
		got, ok := FranchiseOverall(tc.owner, tc.talent, tc.coach)
		if !ok || got != tc.want {
			t.Fatalf("%+v: got %v, %t", tc, got, ok)
		}
	}
}

func TestFranchiseOverallRejectsInvalidComponent(t *testing.T) {
	for _, score := range []float64{-1, 101, math.Inf(1), math.NaN()} {
		for _, values := range [][3]float64{{score, 50, 50}, {50, score, 50}, {50, 50, score}} {
			if _, ok := FranchiseOverall(values[0], values[1], values[2]); ok {
				t.Fatalf("accepted %v", values)
			}
		}
	}
}

func TestFranchiseOverallDisplayScale(t *testing.T) {
	for _, tc := range []struct{ raw, want float64 }{
		{0, 45}, {36, 45}, {37, 45}, {57.75, 72.5}, {78.5, 100}, {82, 100}, {100, 100},
	} {
		if got := FranchiseOverallDisplay(tc.raw); got != tc.want {
			t.Errorf("raw %v: got %v, want %v", tc.raw, got, tc.want)
		}
	}
}

func TestFranchiseTalentUsesDistinctRatedCandidatesInDraftOrder(t *testing.T) {
	key := catalog.TeamKey{Season: 2025, Franchise: "BUF"}
	rated := func(id string, score float64) catalog.Candidate { return catalog.Candidate{ID: id, Rating: &score} }
	f := fixture{key: {
		"QB":   {rated("qb", 75), rated("qb-short-sample", 99)},
		"RB":   {rated("rb", 70)},
		"WR":   {rated("wr", 90), rated("wr", 90), rated("wr2", 40)},
		"TE":   {rated("te", 65)},
		"D/ST": {rated("D/ST:BUF", 80)},
		"K":    {{ID: "unrated"}, rated("k", 0)},
	}}
	got, ok := FranchiseTalent(f, key)
	if !ok || got != 60 {
		t.Fatalf("got %v, %t; want 60", got, ok)
	}
}

func TestFranchiseTalentRequiresAllSevenRatedSlots(t *testing.T) {
	key := catalog.TeamKey{Season: 2025, Franchise: "BUF"}
	if _, ok := FranchiseTalent(fixture{key: {}}, key); ok {
		t.Fatal("published a score for an incomplete lineup")
	}
}
