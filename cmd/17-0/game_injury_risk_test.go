package main

import (
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
)

func TestInjuryRiskBandBoundaries(t *testing.T) {
	for _, tt := range []struct {
		onset float64
		band  string
	}{{.006, "low"}, {.01299, "low"}, {.013, "moderate"}, {.02099, "moderate"}, {.021, "high"}, {.03, "high"}} {
		if got := injuryRiskBand(tt.onset); got != tt.band {
			t.Errorf("onset %v: got %q, want %q", tt.onset, got, tt.band)
		}
	}
}

func TestInjuryRiskIsStandardOnly(t *testing.T) {
	idx := bundledNamingCatalog(t)
	api := &gameAPI{index: idx}
	key := catalog.TeamKey{Franchise: "LV", Season: 2002}
	state := gameState{Mode: "standard", State: draft.State{Franchise: key, Draw: key}}
	v, err := api.view(state)
	if err != nil {
		t.Fatal(err)
	}
	for slot, options := range v.Previews {
		for _, p := range options {
			if (p.InjuryRisk != "") != (slot != "D/ST") {
				t.Fatalf("unexpected risk for %s: %q", slot, p.InjuryRisk)
			}
		}
	}
	state.State.Roster[draft.QB] = draft.Selection{Draw: key, ID: v.Previews["QB"][0].ID}
	for _, mode := range []string{"standard", "pro"} {
		state.Mode = mode
		v, err := api.view(state)
		if err != nil {
			t.Fatal(err)
		}
		risk := v.Roster[0].Pick.Player.InjuryRisk
		if (risk != "") != (mode == "standard") {
			t.Fatalf("%s locked QB risk: %q", mode, risk)
		}
	}
}
