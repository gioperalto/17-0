package simulation

import (
	"crypto/sha256"
	"encoding/binary"
)

// OutcomeDraws deterministically derives one uniform [0, 1) draw per game
// from a caller-provided season seed. The versioned domain keeps these draws
// independent of other modeled events; counterfactuals reuse the same draws.
func OutcomeDraws(seed [32]byte) [Games]float64 {
	const domain = "17-0:season-outcome:v1\x00"
	var input [len(domain) + 32 + 1]byte
	copy(input[:], domain)
	copy(input[len(domain):], seed[:])
	var draws [Games]float64
	for i := range draws {
		input[len(input)-1] = byte(i + 1)
		digest := sha256.Sum256(input[:])
		// Use 53 bits so even the largest value stays strictly below one.
		draws[i] = float64(binary.BigEndian.Uint64(digest[:8])>>11) * 0x1p-53
	}
	return draws
}
