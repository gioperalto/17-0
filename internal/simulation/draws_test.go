package simulation

import "testing"

func TestOutcomeDrawsAreStableAndUseOneDrawPerGame(t *testing.T) {
	seed := [32]byte{}
	got := OutcomeDraws(seed)
	if got[0] != 0x1.d1aa207aabea7p-1 || got[1] != 0x1.8d3ed3adb6f86p-2 || got[16] != 0x1.98e1223eac318p-3 {
		t.Fatalf("outcome draw golden vector changed: %x", got)
	}
	if again := OutcomeDraws(seed); again != got {
		t.Fatal("the same seed produced different outcome draws")
	}
	seed[31] = 1
	other := OutcomeDraws(seed)
	seen := make(map[float64]bool, Games)
	for i, draw := range got {
		if !(draw >= 0 && draw < 1) || seen[draw] || draw == other[i] {
			t.Fatalf("unexpected draw at game %d: %g", i+1, draw)
		}
		seen[draw] = true
	}
}
