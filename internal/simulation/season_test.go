package simulation

import (
	"slices"
	"testing"
)

func TestSimulateAppliesAbsencesAndReplaysIndividualReturn(t *testing.T) {
	var draws [Games]float64
	for i := range draws {
		draws[i] = .5
	}
	model := func(_ int, absent []string) float64 {
		p := .8
		if slices.Contains(absent, "qb") {
			p -= .4
		}
		if slices.Contains(absent, "te") {
			p -= .1
		}
		return p
	}
	got, err := Simulate(draws, []Absence{{"qb", 8, 2}, {"te", 9, 1}}, model)
	if err != nil {
		t.Fatal(err)
	}
	if got.Wins != 15 || got.Losses != 2 || got.FirstLoss != 8 {
		t.Fatalf("unexpected record: %+v", got)
	}
	for _, i := range []int{7, 8} {
		if !slices.Equal(got.Games[i].CostWin, []string{"qb"}) {
			t.Fatalf("game %d: %+v", i+1, got.Games[i])
		}
	}
	if !got.Games[6].Won || !got.Games[9].Won {
		t.Fatal("absence changed a game outside its interval")
	}
}

func TestSimulateRequiresModel(t *testing.T) {
	if _, err := Simulate([Games]float64{}, nil, nil); err == nil {
		t.Fatal("missing model accepted")
	}
}
