package simulation

import (
	"strings"
	"testing"
)

func TestRecapUsesEnteringRecordAndOnlyCreditsAFlippedResult(t *testing.T) {
	var draws [Games]float64
	for i := range draws {
		draws[i] = .5
	}
	season, err := Simulate(draws, []Absence{{PlayerID: "qb", FirstMissed: 8, Duration: 1}, {PlayerID: "te", FirstMissed: 8, Duration: 1}}, func(_ int, absent []string) float64 {
		p := .75
		for _, id := range absent {
			if id == "qb" {
				p -= .4
			} else {
				p -= .05
			}
		}
		return p
	})
	if err != nil {
		t.Fatal(err)
	}
	got := Recap(season, map[string]string{"qb": "Casey Quarterback", "te": "Taylor Tight End"})
	for _, want := range []string{"Fictional simulation", "16–1", "Game 8", "7–0", "Casey Quarterback", "would have flipped"} {
		if !strings.Contains(got, want) {
			t.Errorf("recap missing %q: %s", want, got)
		}
	}
	if strings.Contains(got, "Taylor Tight End") {
		t.Errorf("recap credited a noncausal absence: %s", got)
	}
}

func TestRecapDoesNotInventInjuriesOrAFirstLoss(t *testing.T) {
	var draws [Games]float64
	for _, chance := range []float64{0, 1} {
		season, err := Simulate(draws, nil, func(int, []string) float64 { return chance })
		if err != nil {
			t.Fatal(err)
		}
		got := Recap(season, nil)
		if strings.Contains(got, "injur") || strings.Contains(got, "player") {
			t.Errorf("recap invented an injury: %s", got)
		}
		if chance == 1 && (!strings.Contains(got, "17–0") || strings.Contains(got, "first loss")) {
			t.Errorf("invalid perfect-season recap: %s", got)
		}
	}
}
