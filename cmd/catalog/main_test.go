package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRejectsNonportableOutputNames(t *testing.T) {
	dir := t.TempDir()
	err := run([]string{"-input", t.TempDir(), "-out", filepath.Join(dir, "café.json"), "-audit", filepath.Join(dir, "cafe\u0301.json")}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "portable filename") {
		t.Fatalf("want portable-name rejection before input read; got %v", err)
	}
}

func TestRunChecksTheSameInputPathItBuildsFrom(t *testing.T) {
	local, distant := t.TempDir(), t.TempDir()
	child := filepath.Join(distant, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(local, "link")
	if err := os.Symlink(child, link); err != nil {
		t.Fatal(err)
	}
	input := link + string(os.PathSeparator) + ".."
	err := run([]string{"-input", input, "-out", filepath.Join(local, "games.csv"), "-audit", filepath.Join(t.TempDir(), "audit.json")}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "parent traversal") {
		t.Fatalf("want explicit rejection of ambiguous input; got %v", err)
	}
}

func TestRunRejectsParentTraversalInOutput(t *testing.T) {
	dir := t.TempDir()
	out := dir + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "catalog.json"
	err := run([]string{"-input", t.TempDir(), "-out", out, "-audit", filepath.Join(dir, "audit.json")}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "parent traversal") {
		t.Fatalf("want explicit rejection of ambiguous output; got %v", err)
	}
}

func TestRunRejectsCaseAliasedOutputs(t *testing.T) {
	dir := t.TempDir()
	err := run([]string{"-input", t.TempDir(), "-out", filepath.Join(dir, "catalog.json"), "-audit", filepath.Join(dir, "CATALOG.json")}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "must differ") {
		t.Fatalf("want alias rejection before input read; got %v", err)
	}
}

func TestRunRejectsOutputInsideInputTree(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "games.csv")
	if err := os.WriteFile(path, []byte("original input"), 0600); err != nil {
		t.Fatal(err)
	}
	err := run([]string{"-input", dir, "-out", path, "-audit", filepath.Join(t.TempDir(), "audit.json")}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "outside the input directory") {
		t.Fatalf("want output rejection before input read; got %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "original input" {
		t.Fatalf("input changed: %q, %v", got, err)
	}
}

func TestRunDoesNotReplaceCatalogWhenInputCannotBeAudited(t *testing.T) {
	dir := t.TempDir()
	input := t.TempDir()
	out := filepath.Join(dir, "catalog.json")
	if err := os.WriteFile(out, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	err := run([]string{"-input", input, "-out", out, "-audit", filepath.Join(dir, "audit.json")}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "games.csv") {
		t.Fatalf("unexpected error: %v", err)
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != "existing" {
		t.Fatalf("existing catalog was replaced: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "audit.json")); !os.IsNotExist(err) {
		t.Fatalf("audit unexpectedly exists: %v", err)
	}
}
