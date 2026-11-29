package accounts

import (
	"crypto/rand"
	"encoding/hex"
)

var handleModifiers = [16]string{
	"cinder", "copper", "ember", "frost", "ghost", "granite", "ivory", "jade",
	"midnight", "neon", "onyx", "quiet", "rogue", "silver", "thunder", "velvet",
}

var handlePlays = [16]string{
	"audible", "blitz", "bootleg", "bullrush", "comeback", "crowhop", "draw", "flat",
	"handoff", "option", "outpost", "pylon", "reverse", "rollout", "sweep", "wheel",
}

func generatedHandle() string {
	var draw [5]byte
	rand.Read(draw[:])
	return handleModifiers[draw[0]>>4] + "-" + handlePlays[draw[0]&15] + "-" + hex.EncodeToString(draw[1:])
}
