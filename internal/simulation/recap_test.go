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
	season, err := Simulate(draws, []Absence{{PlayerID: "qb", FirstMissed: 8, Duration: 1}, {PlayerID: "te", FirstMissed: 8, Duration: 2}, {PlayerID: "wr", FirstMissed: 17, Duration: 3}}, func(_ int, absent []string) float64 {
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
	got := Recap(season, map[string]string{"qb": "Casey Quarterback", "te": "Taylor Tight End", "wr": "Wes Receiver"})
	for _, want := range []string{"16–1", "Game 8", "7–0", "9-game winning run", "Casey Quarterback missed Game 8 with an injury", "available again in Game 9", "Taylor Tight End missed Games 8–9", "available again in Game 10", "Wes Receiver missed Game 17", "no return was recorded", "Having Casey Quarterback available would have flipped"} {
		if !strings.Contains(got, want) {
			t.Errorf("recap missing %q: %s", want, got)
		}
	}
	if strings.Contains(got, "Having Taylor Tight End available would have flipped") {
		t.Errorf("recap credited a noncausal absence: %s", got)
	}
	if strings.Contains(strings.ToLower(got), "simulat") {
		t.Errorf("recap uses simulation labels: %s", got)
	}
}

func TestRecapReportsInjuryWithoutAnUnchangedOutcomeAside(t *testing.T) {
	var draws [Games]float64
	draws[0] = .9
	season, err := Simulate(draws, []Absence{{PlayerID: "qb", FirstMissed: 1, Duration: 1}}, func(_ int, absent []string) float64 {
		if len(absent) > 0 {
			return .6
		}
		return .8
	})
	if err != nil {
		t.Fatal(err)
	}
	got := Recap(season, map[string]string{"qb": "Casey Quarterback"})
	if !strings.Contains(got, "16–1") || !strings.Contains(got, "Casey Quarterback missed Game 1") || strings.Contains(got, "No individual return") {
		t.Errorf("expected the loss and injury without an unchanged-outcome aside: %s", got)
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
