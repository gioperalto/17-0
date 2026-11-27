package simulation

import (
	"slices"
	"testing"
)

func TestAvailabilityDoesNotChangeEarlierGamesAndAllowsReturns(t *testing.T) {
	got, err := BuildAvailability([]Absence{{"qb", 8, 2}, {"te", 9, 1}, {"qb", 17, 3}})
	if err != nil {
		t.Fatal(err)
	}
	for game, want := range map[int][]string{7: nil, 8: {"qb"}, 9: {"qb", "te"}, 10: nil, 16: nil, 17: {"qb"}} {
		if !slices.Equal(got[game-1], want) {
			t.Fatalf("game %d: got %v, want %v", game, got[game-1], want)
		}
	}
}

func TestAvailabilityRejectsInvalidOrOverlappingAbsences(t *testing.T) {
	for _, bad := range [][]Absence{{{"", 8, 2}}, {{"qb", 0, 1}}, {{"qb", 18, 1}}, {{"qb", 7, 0}}, {{"qb", 8, 2}, {"qb", 9, 1}}} {
		if _, err := BuildAvailability(bad); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
}
