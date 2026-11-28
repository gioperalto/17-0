package main

import (
	"crypto/sha256"
	"fmt"
	"math/rand/v2"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/simulation"
)

// seasonVenues assigns fictional sites, not reconstructed historical venues.
// Keep the divisional designations and balance the remainder to the calibrated
// eight home, eight away, and one neutral reference slate.
func seasonVenues(schedule [simulation.Games]catalog.OpponentContext, seed [32]byte) ([simulation.Games]string, error) {
	var venues [simulation.Games]string
	var unassigned []int
	home, away := 0, 0
	for i, game := range schedule {
		switch game.Designation {
		case "home":
			home++
		case "away":
			away++
		case "":
			unassigned = append(unassigned, i)
		default:
			return venues, fmt.Errorf("invalid venue designation on game %d", i+1)
		}
		venues[i] = game.Designation
	}
	if home != 3 || away != 3 {
		return venues, fmt.Errorf("expected three home and three away divisional designations")
	}
	stream := sha256.Sum256(append([]byte("17-0:fictional-venues:v1\x00"), seed[:]...))
	rng := rand.New(rand.NewChaCha8(stream))
	rng.Shuffle(len(unassigned), func(i, j int) { unassigned[i], unassigned[j] = unassigned[j], unassigned[i] })
	for i, slot := range unassigned {
		switch {
		case i < 5:
			venues[slot] = "home"
		case i < 10:
			venues[slot] = "away"
		default:
			venues[slot] = "neutral"
		}
	}
	return venues, nil
}
