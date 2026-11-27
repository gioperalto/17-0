package catalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const (
	schemaVersion   = 1
	envelopeVersion = 1
	maxPayloadBytes = 16 << 20
	// JSON encodes []byte using base64. Allow the encoded payload and metadata.
	maxSnapshotBytes = (maxPayloadBytes+2)/3*4 + 4096
)

type snapshot struct {
	Version int    `json:"envelope_version"`
	SHA256  string `json:"sha256"`
	Payload []byte `json:"payload"`
}

// Load opens a validated mounted snapshot or seeds it from a release artifact.
// seedSHA256 pins the original builder bytes (and may also validate a legacy
// raw mounted file). A valid mounted catalog always wins over the seed. With no
// mount, a configured seed is loaded in memory only. With neither configured,
// Load returns nil for development mode. Volume writers must be exclusive.
func Load(mountDir, seedPath, seedSHA256 string) (*Index, error) {
	if mountDir == "" {
		if seedPath == "" && seedSHA256 == "" {
			return nil, nil
		}
		_, idx, err := loadSeed(seedPath, seedSHA256)
		return idx, err
	}
	mount, err := filepath.EvalSymlinks(mountDir)
	if err != nil {
		return nil, fmt.Errorf("catalog mount: %w", err)
	}
	active := filepath.Join(mount, "catalog.json")
	data, readErr := readRegular(active, maxSnapshotBytes)
	var problem error
	switch {
	case readErr == nil:
		idx, err := decodeMounted(data, seedSHA256)
		if err == nil {
			return idx, nil
		}
		problem = err
	case errors.Is(readErr, os.ErrNotExist), errors.Is(readErr, errOversize):
		problem = readErr
	default:
		// An unreadable file or non-regular entry is not evidence of corruption.
		return nil, fmt.Errorf("mounted catalog: %w", readErr)
	}
	if seedPath == "" {
		return nil, fmt.Errorf("mounted catalog unavailable; no release seed configured: %w", problem)
	}
	seed, err := externalSeedPath(mount, seedPath)
	if err != nil {
		return nil, err
	}
	data, idx, err := loadSeed(seed, seedSHA256)
	if err != nil {
		return nil, fmt.Errorf("mounted catalog unavailable (%v): %w", problem, err)
	}
	if err := writeSnapshot(active, snapshot{envelopeVersion, seedSHA256, data}); err != nil {
		return nil, fmt.Errorf("persist release seed: %w", err)
	}
	return idx, nil
}

func externalSeedPath(mount, seed string) (string, error) {
	abs := func(path string) (string, error) {
		path, err := filepath.EvalSymlinks(path)
		if err != nil {
			return "", err
		}
		return filepath.Abs(path)
	}
	mount, err := abs(mount)
	if err != nil {
		return "", fmt.Errorf("catalog mount: %w", err)
	}
	seed, err = abs(seed)
	if err != nil {
		return "", fmt.Errorf("release seed: %w", err)
	}
	mounted, err := os.Stat(mount)
	if err != nil {
		return "", fmt.Errorf("catalog mount: %w", err)
	}
	// Compare directory identities, not spelling: some filesystems fold case
	// or Unicode and return different names for the same directory.
	for dir := filepath.Dir(seed); ; dir = filepath.Dir(dir) {
		ancestor, err := os.Stat(dir)
		if err != nil {
			return "", fmt.Errorf("release seed parent: %w", err)
		}
		if os.SameFile(mounted, ancestor) {
			return "", fmt.Errorf("release seed must be outside the catalog mount")
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	return seed, nil
}

var errOversize = errors.New("catalog exceeds size limit")

func readRegular(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	if info.Size() > limit {
		return nil, errOversize
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(data)) > limit {
		return nil, errOversize
	}
	return data, err
}

func loadSeed(path, pin string) ([]byte, *Index, error) {
	if path == "" {
		return nil, nil, fmt.Errorf("release seed path is required")
	}
	data, err := readRegular(path, maxPayloadBytes)
	if err != nil {
		return nil, nil, fmt.Errorf("release seed: %w", err)
	}
	idx, err := decodePayload(data, pin)
	if err != nil {
		return nil, nil, fmt.Errorf("release seed: %w", err)
	}
	return data, idx, nil
}

func decodeMounted(data []byte, pin string) (*Index, error) {
	// Only fall back to raw v1 if its exact bytes match a trusted pin. A valid
	// envelope needs no seed configuration on subsequent starts.
	var s snapshot
	if err := decodeStrict(data, &s); err != nil {
		if pin == "" {
			return nil, fmt.Errorf("snapshot envelope: %w", err)
		}
		return decodePayload(data, pin)
	}
	if s.Version != envelopeVersion {
		return nil, fmt.Errorf("unsupported catalog envelope version %d", s.Version)
	}
	return decodePayload(s.Payload, s.SHA256)
}

func decodePayload(data []byte, pin string) (*Index, error) {
	if len(data) > maxPayloadBytes {
		return nil, errOversize
	}
	digest, err := hex.DecodeString(pin)
	if err != nil || len(digest) != sha256.Size {
		return nil, fmt.Errorf("catalog checksum must be a 64-digit hexadecimal SHA-256")
	}
	sum := sha256.Sum256(data)
	if !bytes.Equal(sum[:], digest) {
		return nil, fmt.Errorf("catalog checksum mismatch")
	}
	var c Catalog
	if err := decodeStrict(data, &c); err != nil {
		return nil, fmt.Errorf("catalog schema: %w", err)
	}
	return buildIndex(c)
}

func decodeStrict(data []byte, target any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("unexpected data after JSON document")
	}
	return nil
}

func writeSnapshot(path string, s snapshot) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".catalog-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := json.NewEncoder(f).Encode(s); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
