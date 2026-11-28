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

func TestFranchiseDisplayScale(t *testing.T) {
	for _, tc := range []struct{ owner, talent, coach, want float64 }{
		{0, 0, 0, 45}, {30, 50, 32, 45}, {52.5, 67.25, 53.5, 72.5}, {75, 84.5, 75, 100}, {100, 100, 100, 100},
	} {
		want := FranchiseDisplayScores{tc.want, tc.want, tc.want, tc.want}
		if got, ok := FranchiseRatingsForDisplay(tc.owner, tc.talent, tc.coach); !ok || got != want {
			t.Errorf("%+v: got %+v, %t, want %+v", tc, got, ok, want)
		}
	}
	if _, ok := FranchiseRatingsForDisplay(50, math.NaN(), 50); ok {
		t.Fatal("accepted invalid component")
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
