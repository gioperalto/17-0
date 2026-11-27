package simulation

import (
	"crypto/sha256"
	"math/rand/v2"
)

// ScheduleOrder returns zero-based matchup slot indices in fictional game
// order. It preserves every slot and assigns no dates or physical venues.
func ScheduleOrder(seed [32]byte) [Games]int {
	const domain = "17-0:season-schedule:v1\x00"
	var input [len(domain) + 32]byte
	copy(input[:], domain)
	copy(input[len(domain):], seed[:])
	rng := rand.New(rand.NewChaCha8(sha256.Sum256(input[:])))
	var order [Games]int
	for i := range order {
		order[i] = i
	}
	rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	return order
}
