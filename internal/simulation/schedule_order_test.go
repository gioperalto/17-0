package simulation

import "testing"

func TestScheduleOrderIsASeededPermutation(t *testing.T) {
	var seed [32]byte
	seed[0] = 42
	order := ScheduleOrder(seed)
	if order != ScheduleOrder(seed) {
		t.Fatal("same season seed changed game order")
	}
	var seen [Games]bool
	for _, slot := range order {
		if slot < 0 || slot >= Games || seen[slot] {
			t.Fatalf("order is not a permutation of the 17 matchup slots: %v", order)
		}
		seen[slot] = true
	}
	seed[0]++
	if order == ScheduleOrder(seed) {
		t.Fatal("distinct fixture seeds produced the same game order")
	}
}
