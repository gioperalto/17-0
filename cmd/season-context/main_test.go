package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
)

func TestWriteArtifact(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "context.json.gz")
	artifact := catalog.SeasonContextArtifact{Version: 1, Seasons: []catalog.SeasonContext{{Season: 2025, Franchise: "BUF"}}}
	if err := writeArtifact(out, artifact); err != nil {
		t.Fatal(err)
	}
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	original := read(out)
	r, err := gzip.NewReader(bytes.NewReader(original))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	var got catalog.SeasonContextArtifact
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &got); err != nil || !reflect.DeepEqual(got, artifact) {
		t.Fatalf("invalid artifact: %+v, %v", got, err)
	}
	again := filepath.Join(dir, "again.json.gz")
	if err := writeArtifact(again, artifact); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, read(again)) {
		t.Fatal("gzip output is not byte reproducible")
	}
	artifact.Version++
	if err := writeArtifact(out, artifact); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected existing destination rejection, got %v", err)
	}
	if !bytes.Equal(original, read(out)) {
		t.Fatal("existing output was overwritten")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("unexpected files after failed write: %v, %v", entries, err)
	}
}

func TestRunDoesNotPublishOnInvalidInput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "invalid.csv")
	if err := os.WriteFile(input, []byte("bad,input\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "context.json.gz")
	if err := run([]string{"-games", input, "-standings", input, "-out", out}, io.Discard); err == nil {
		t.Fatal("invalid input accepted")
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid input left an artifact: %v", err)
	}
}
