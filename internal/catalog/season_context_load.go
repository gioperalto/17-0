package catalog

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"slices"
)

const (
	maxContextGzipBytes = 1 << 20
	maxContextJSONBytes = 4 << 20
)

// SeasonContextIndex owns validated historical contexts, separate from the draft catalog.
type SeasonContextIndex struct {
	rows map[TeamKey]SeasonContext
}

// Lookup returns a copy safe to modify. Keys use canonical franchise codes.
func (i *SeasonContextIndex) Lookup(key TeamKey) (SeasonContext, bool) {
	row, ok := i.rows[key]
	row.Opponents = slices.Clone(row.Opponents)
	row.Leadership.Owners = slices.Clone(row.Leadership.Owners)
	row.Leadership.Personnel = slices.Clone(row.Leadership.Personnel)
	row.Leadership.Coaches = slices.Clone(row.Leadership.Coaches)
	if row.RatingInputs != nil {
		inputs := *row.RatingInputs
		row.RatingInputs = &inputs
	}
	return row, ok
}

// LoadSeasonContext reads a standalone, single-member gzip file without writing
// to disk. pin is a trusted SHA-256 of the compressed bytes. playableKeys must
// contain the keys eligible for the draft's franchise draw, not legacy catalog
// keys. No index is returned unless the artifact covers every playable key.
func LoadSeasonContext(path, pin string, playableKeys []TeamKey) (*SeasonContextIndex, error) {
	idx, err := loadSeasonContext(path, pin, playableKeys)
	if err != nil {
		return nil, fmt.Errorf("season context: %w", err)
	}
	return idx, nil
}

func loadSeasonContext(path, pin string, playableKeys []TeamKey) (*SeasonContextIndex, error) {
	digest, err := hex.DecodeString(pin)
	if err != nil || len(digest) != sha256.Size {
		return nil, fmt.Errorf("checksum must be a 64-digit hexadecimal SHA-256")
	}
	compressed, err := readRegular(path, maxContextGzipBytes)
	if err != nil {
		return nil, fmt.Errorf("read gzip: %w", err)
	}
	sum := sha256.Sum256(compressed)
	if !bytes.Equal(sum[:], digest) {
		return nil, fmt.Errorf("checksum mismatch")
	}
	src := bytes.NewReader(compressed)
	gz, err := gzip.NewReader(src)
	if err != nil {
		return nil, fmt.Errorf("gzip: %w", err)
	}
	defer gz.Close()
	gz.Multistream(false)
	raw, err := io.ReadAll(io.LimitReader(gz, maxContextJSONBytes+1))
	if err != nil {
		return nil, fmt.Errorf("gzip: %w", err)
	}
	if len(raw) > maxContextJSONBytes {
		return nil, fmt.Errorf("decompressed JSON exceeds size limit")
	}
	if src.Len() != 0 {
		return nil, fmt.Errorf("trailing data after gzip member")
	}
	var artifact seasonContextWire
	if err := decodeStrict(raw, &artifact); err != nil {
		return nil, fmt.Errorf("schema: %w", err)
	}
	return buildSeasonContextIndex(artifact, playableKeys)
}

func buildSeasonContextIndex(artifact seasonContextWire, playableKeys []TeamKey) (*SeasonContextIndex, error) {
	if artifact.Version != 1 && artifact.Version != 2 {
		return nil, fmt.Errorf("unsupported version %d (want 1 or 2)", artifact.Version)
	}
	if len(playableKeys) == 0 {
		return nil, fmt.Errorf("no playable catalog keys supplied")
	}
	idx := &SeasonContextIndex{rows: make(map[TeamKey]SeasonContext, len(artifact.Seasons))}
	margins := make(map[TeamKey]int64)
	for _, wire := range artifact.Seasons {
		row := wire.SeasonContext
		key := TeamKey{row.Season, row.Franchise}
		if key.Season < 2002 || key.Season > 2025 || !canonicalContextFranchise(key.Season, key.Franchise) {
			return nil, fmt.Errorf("invalid key: %d %q", key.Season, key.Franchise)
		}
		if _, exists := idx.rows[key]; exists {
			return nil, fmt.Errorf("duplicate context: %d %s", key.Season, key.Franchise)
		}
		if want := expectedCompletedGames(OpponentContextKey(key)); row.CompletedGames != want {
			return nil, fmt.Errorf("%d %s: %d completed games, want %d", key.Season, key.Franchise, row.CompletedGames, want)
		}
		var err error
		row.Opponents, err = validateContextSlots(key, wire.Slots, margins)
		if err != nil {
			return nil, fmt.Errorf("%d %s: %w", key.Season, key.Franchise, err)
		}
		if err := validateContextLeadership(row); err != nil {
			return nil, fmt.Errorf("%d %s: %w", key.Season, key.Franchise, err)
		}
		row.RatingInputs, err = validateContextRatings(artifact.Version, wire.Ratings)
		if err != nil {
			return nil, fmt.Errorf("%d %s: %w", key.Season, key.Franchise, err)
		}
		idx.rows[key] = row
	}
	for _, key := range playableKeys {
		if _, ok := idx.rows[key]; !ok {
			return nil, fmt.Errorf("missing playable context: %d %s", key.Season, key.Franchise)
		}
	}
	return idx, nil
}
