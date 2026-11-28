package main

import (
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/simulation"
)

func TestSeasonVenueAllocation(t *testing.T) {
	var schedule [simulation.Games]catalog.OpponentContext
	for _, i := range []int{0, 4, 12} {
		schedule[i].Designation = "home"
	}
	for _, i := range []int{2, 8, 15} {
		schedule[i].Designation = "away"
	}
	for variant := range 25 {
		seed := [32]byte{byte(variant)}
		venues, err := seasonVenues(schedule, seed)
		if err != nil {
			t.Fatal(err)
		}
		again, err := seasonVenues(schedule, seed)
		if err != nil || again != venues {
			t.Fatalf("non-repeatable venue assignment: %v %v", venues, err)
		}
		counts := make(map[string]int)
		for i, field := range venues {
			counts[field]++
			if want := schedule[i].Designation; want != "" && field != want {
				t.Fatalf("lost divisional designation on game %d", i+1)
			}
		}
		if len(counts) != 3 || counts["home"] != 8 || counts["away"] != 8 || counts["neutral"] != 1 {
			t.Fatalf("unexpected fictional venues: %v", counts)
		}
	}
	schedule[0].Designation = "invalid"
	if _, err := seasonVenues(schedule, [32]byte{}); err == nil {
		t.Fatal("accepted invalid designation")
	}
}
