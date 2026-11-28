package main

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"

	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
)

// Measure the playable candidate, not NFL probabilities or the performance of
// strategic drafters. The policy chooses the first legal slot in random order.
func TestHistoricalPlayableSeasonBalance(t *testing.T) {
	if os.Getenv("M20_BALANCE_AUDIT") != "true" {
		t.Skip("set M20_BALANCE_AUDIT=true")
	}
	f, err := os.Open("../../release/catalog.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	raw, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	seedPath := filepath.Join(t.TempDir(), "catalog.json")
	if err := os.WriteFile(seedPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	idx, err := catalog.Load("", seedPath, "22f963da8044478d25789a8a389a83788f023130e8302a51d33a0837b1eaa0eb")
	if err != nil {
		t.Fatal(err)
	}
	var keys []catalog.TeamKey
	for _, k := range idx.Keys() {
		if k.Season >= draft.FirstSeason {
			keys = append(keys, k)
		}
	}
	if len(keys) != 768 {
		t.Fatalf("wrong draft pool: %d", len(keys))
	}
	context, err := catalog.LoadSeasonContext("../../release/season-context-v2.json.gz", "9d58913e51526d5c8367364bb78c32177329032c3ecc3748affcd2c3861fe73d", keys)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewChaCha8([32]byte{17}))
	engine, err := draft.New(idx, rng.IntN)
	if err != nil {
		t.Fatal(err)
	}
	run := playableSeasonRunner(idx, context)
	const n = 16384
	var histogram [18]int
	var wins, causal int
	franchises := make(map[catalog.TeamKey]bool)
	for i := range n {
		state, err := engine.Start()
		if err != nil {
			t.Fatal(err)
		}
		franchises[state.Franchise] = true
		for range gameSlots {
			picked := false
			for _, j := range rng.Perm(len(gameSlots)) {
				next, err := engine.Pick(state, gameSlots[j].slot)
				if err == nil {
					state = next
					picked = true
					break
				}
			}
			if !picked {
				t.Fatalf("draft %d stalled", i)
			}
		}
		var input [8]byte
		binary.BigEndian.PutUint64(input[:], uint64(i))
		season, err := run(state, sha256.Sum256(input[:]))
		if err != nil {
			t.Fatalf("draft %d: %v", i, err)
		}
		if season.Wins+season.Losses != 17 || season.Wins < 0 || season.Wins > 17 {
			t.Fatalf("invalid record: %d–%d", season.Wins, season.Losses)
		}
		histogram[season.Wins]++
		wins += season.Wins
		for _, g := range season.Games {
			if len(g.CostWin) > 0 {
				causal++
				break
			}
		}
	}
	t.Logf("%d randomly drafted seasons from %d franchise-seasons; mean wins %.3f; 17–0 %d; seasons with a modeled injury flipping at least one loss %d; wins histogram (0..17): %v", n, len(franchises), float64(wins)/n, histogram[17], causal, histogram)
}
