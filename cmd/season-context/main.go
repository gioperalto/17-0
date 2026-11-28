// Command season-context builds a standalone historical context artifact offline.
package main

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gioperalto/17-0/internal/catalog"
)

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, log io.Writer) error {
	flags := flag.NewFlagSet("season-context", flag.ContinueOnError)
	flags.SetOutput(log)
	gamesPath := flags.String("games", "", "local nflverse games CSV")
	standingsPath := flags.String("standings", "", "local published division standings CSV")
	ratings := flags.Bool("ratings", false, "include derived Ownership and Coaching display scores (version 2)")
	out := flags.String("out", "", "new output file (.json.gz); existing files are not replaced")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *gamesPath == "" || *standingsPath == "" || *out == "" {
		return fmt.Errorf("provide -games, -standings and -out; see -help")
	}
	for _, part := range strings.FieldsFunc(*out, func(r rune) bool { return r < 128 && os.IsPathSeparator(uint8(r)) }) {
		if part == ".." {
			return fmt.Errorf("parent traversal is ambiguous in output paths containing symlinks: %q", *out)
		}
	}
	games, err := os.Open(*gamesPath)
	if err != nil {
		return err
	}
	defer games.Close()
	standings, err := os.Open(*standingsPath)
	if err != nil {
		return err
	}
	defer standings.Close()
	build := catalog.BuildSeasonContextArtifact
	if *ratings {
		build = catalog.BuildRatedSeasonContextArtifact
	}
	artifact, err := build(games, standings)
	if err != nil {
		return err
	}
	if err := writeArtifact(*out, artifact); err != nil {
		return fmt.Errorf("write %s: %w", *out, err)
	}
	fmt.Fprintf(log, "Wrote %d franchise-seasons to %s\n", len(artifact.Seasons), *out)
	return nil
}

func writeArtifact(path string, artifact catalog.SeasonContextArtifact) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".season-context-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	compressed := gzip.NewWriter(f) // Default header has no timestamp or filename.
	encodeErr := json.NewEncoder(compressed).Encode(artifact)
	if err := errors.Join(encodeErr, compressed.Close(), f.Close()); err != nil {
		return err
	}
	// Like a rename, the completed file becomes visible atomically. Unlike a
	// rename, Link never replaces an input or any existing destination alias.
	return os.Link(f.Name(), path)
}
