package scoring

import (
	"reflect"
	"slices"
	"testing"
)

func candidate(year int, team, position, id string, games int, avg, floor, ceiling float64) Candidate {
	return Candidate{year, team, position, id, Summary{Games: games, Average: avg, Floor: floor, Ceiling: ceiling}}
}

func TestRankNormalizesEachSeasonAndPosition(t *testing.T) {
	in := []Candidate{
		candidate(2000, "KC", "QB", "early", 4, 10, 8, 17), candidate(2000, "BUF", "QB", "early-low", 4, 5, 9, 10),
		candidate(2025, "KC", "QB", "late", 4, 30, 25, 40), candidate(2025, "BUF", "QB", "late-low", 4, 20, 26, 30),
		candidate(2025, "KC", "K", "kicker", 4, 40, 35, 45),
	}
	r, err := RankCandidates(in)
	if err != nil {
		t.Fatal(err)
	}
	if q := r.ByPosition["QB"]; len(q) != 4 || q[0].ID != "early" || q[1].ID != "late" || q[0].Rating != 80 || q[1].Rating != 80 || q[0].OverallRank != 1 || q[1].OverallRank != 2 || q[3].Rating != 20 {
		t.Fatalf("QB rankings: %+v", q)
	}
	if k := r.ByPosition["K"]; len(k) != 1 || k[0].Rating != 50 || k[0].OverallRank != 1 {
		t.Fatalf("kicker ranking: %+v", k)
	}
	slices.Reverse(in)
	reversed, err := RankCandidates(in)
	if err != nil || !reflect.DeepEqual(r, reversed) {
		t.Fatalf("order dependence: %+v, %v", reversed, err)
	}
}

func TestRankShrinkAndTeamFallback(t *testing.T) {
	r, err := RankCandidates([]Candidate{
		candidate(2025, "KC", "WR", "small", 3, 22, 18, 28), candidate(2025, "KC", "WR", "large", 16, 21, 17, 27),
		candidate(2025, "BUF", "WR", "low1", 16, 5, 3, 7), candidate(2025, "BUF", "WR", "low2", 16, 10, 8, 12),
		candidate(2025, "KC", "WR", "flash", 2, 100, 99, 101), candidate(2000, "NYJ", "K", "only", 1, 6, 6, 6),
	})
	if err != nil {
		t.Fatal(err)
	}
	picks := r.ByTeam[TeamRole{2025, "KC", "WR"}]
	if len(picks) != 3 || picks[0].ID != "large" || picks[1].ID != "small" || picks[2].ID != "flash" || !picks[2].Fallback {
		t.Fatalf("team candidates: %+v", picks)
	}
	gap := r.ByTeam[TeamRole{2000, "NYJ", "K"}]
	if len(gap) != 1 || gap[0].OverallRank != 0 || !gap[0].Fallback || !reflect.DeepEqual(r.NoComparison, []SeasonRole{{2000, "K"}}) {
		t.Fatalf("gap: %+v, %+v", gap, r.NoComparison)
	}
}

func TestRankPreservesTiesFromWeeklyScores(t *testing.T) {
	input := []Candidate{
		candidate(2000, "KC", "WR", "short", 4, 0, 0, 0), candidate(2000, "BUF", "WR", "long", 12, 0, 0, 0),
		candidate(2000, "NYJ", "WR", "high", 4, 0, 0, 0), candidate(2000, "NE", "WR", "higher", 4, 0, 0, 0),
	}
	points := []Points{10, 30, 110, 120}
	for i := range input {
		input[i].Summary, _ = Summarize(slices.Repeat([]Points{points[i]}, input[i].Games))
	}
	r, err := RankCandidates(input)
	if err != nil {
		t.Fatal(err)
	}
	q := r.ByPosition["WR"]
	if q[2].ID != "long" || q[3].ID != "short" || q[2].Rating != 100.0/6 || q[2].Rating != q[3].Rating {
		t.Fatalf("split exact source tie: %+v", q)
	}
}

func TestRankKeepsIdenticalStatsTiedAcrossSampleSizes(t *testing.T) {
	r, err := RankCandidates([]Candidate{
		candidate(2000, "KC", "WR", "short", 4, .1, .1, .1), candidate(2000, "BUF", "WR", "long", 8, .1, .1, .1),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range r.ByPosition["WR"] {
		if c.Rating != 50 || c.AveragePercentile != 50 || c.FloorPercentile != 50 || c.CeilingPercentile != 50 {
			t.Fatalf("split tie: %+v", c)
		}
	}
}

func TestRankCompositeTieUsesAveragePercentile(t *testing.T) {
	r, err := RankCandidates([]Candidate{
		candidate(2000, "KC", "WR", "higher-average", 4, 30, 1, 51), candidate(2000, "BUF", "WR", "lower-average", 4, 20, 4, 52),
		candidate(2000, "NYJ", "WR", "third", 4, 10, 2, 50), candidate(2000, "NE", "WR", "fourth", 4, 9, 3, 53),
	})
	if err != nil {
		t.Fatal(err)
	}
	q := r.ByPosition["WR"]
	if q[0].ID != "higher-average" || q[1].ID != "lower-average" || q[0].Rating != q[1].Rating {
		t.Fatalf("composite tie ordered incorrectly: %+v", q)
	}
}

func TestRankMidpointTiesAndDuplicate(t *testing.T) {
	a := candidate(2000, "KC", "WR", "one", 3, 15, 10, 20)
	b := candidate(2000, "BUF", "WR", "two", 3, 15, 10, 20)
	c := candidate(2000, "NYJ", "WR", "three", 3, 5, 0, 10)
	r, err := RankCandidates([]Candidate{a, b, c})
	if err != nil {
		t.Fatal(err)
	}
	q := r.ByPosition["WR"]
	if len(q) != 3 || q[0].ID != "two" || q[0].Rating != 75 || q[1].Rating != 75 || q[2].Rating != 0 {
		t.Fatalf("ties: %+v", q)
	}
	if _, err := RankCandidates([]Candidate{a, a}); err == nil {
		t.Fatal("accepted duplicate")
	}
}
