// Command catalog builds the offline draft catalog and coverage audit.
package main

import (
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
	flags := flag.NewFlagSet("catalog", flag.ContinueOnError)
	flags.SetOutput(log)
	input := flags.String("input", "", "directory with local nflverse assets")
	last := flags.Int("through", 2025, "latest completed season in the input snapshot")
	out := flags.String("out", "catalog.json", "derived catalog output path")
	audit := flags.String("audit", "catalog-audit.json", "coverage audit output path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *input == "" || *out == "" || *audit == "" {
		return fmt.Errorf("provide -input and distinct output paths; see -help")
	}
	for _, path := range []string{*input, *out, *audit} {
		for _, part := range strings.FieldsFunc(path, func(r rune) bool { return r < 128 && os.IsPathSeparator(uint8(r)) }) {
			if part == ".." {
				return fmt.Errorf("parent traversal is ambiguous in paths containing symlinks: %q", path)
			}
		}
	}
	// Resolve parent directories so aliases cannot route both renames to one path.
	canonical := func(path string) (string, error) {
		name := filepath.Base(path)
		if !portableOutputName(name) {
			return "", fmt.Errorf("use a portable filename for output: %q", name)
		}
		dir, err := filepath.EvalSymlinks(filepath.Dir(path))
		if err != nil {
			return "", err
		}
		return filepath.Abs(filepath.Join(dir, name))
	}
	cpath, err := canonical(*out)
	if err != nil {
		return err
	}
	apath, err := canonical(*audit)
	if err != nil {
		return err
	}
	inputPath, err := filepath.Abs(*input)
	if err != nil {
		return err
	}
	inputPath, err = filepath.EvalSymlinks(inputPath)
	if err != nil {
		return err
	}
	if err := validatePaths(inputPath, cpath, apath); err != nil {
		return err
	}
	c, a, err := catalog.Build(inputPath, *last)
	if err != nil {
		return err
	}
	if err := writeJSON(apath, a); err != nil {
		return err
	}
	if err := writeJSON(cpath, c); err != nil {
		return err
	}
	fmt.Fprintf(log, "Audited %d–%d; wrote %d franchise-seasons to %s and coverage to %s\n", 2000, *last, len(c.Teams), cpath, apath)
	return nil
}

// Restrict the final component so case folding suffices for comparisons even
// on filesystems that also normalize Unicode or strip trailing periods.
func portableOutputName(name string) bool {
	if name == "" || strings.HasSuffix(name, ".") {
		return false
	}
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func validatePaths(input, out, audit string) error {
	root, err := os.Stat(input)
	if err != nil {
		return err
	}
	if !root.IsDir() {
		return fmt.Errorf("catalog input must be a directory")
	}
	var parents [2]os.FileInfo
	for i, path := range []string{out, audit} {
		parent := filepath.Dir(path)
		for p := parent; ; p = filepath.Dir(p) {
			info, err := os.Stat(p)
			if err != nil {
				return err
			}
			if p == parent {
				parents[i] = info
			}
			if os.SameFile(root, info) {
				return fmt.Errorf("outputs must be outside the input directory: %s", path)
			}
			if p == filepath.Dir(p) {
				break
			}
		}
	}
	if os.SameFile(parents[0], parents[1]) && strings.EqualFold(filepath.Base(out), filepath.Base(audit)) {
		return fmt.Errorf("catalog and audit paths must differ, including case")
	}
	a, ae := os.Stat(out)
	b, be := os.Stat(audit)
	if ae == nil && be == nil && os.SameFile(a, b) {
		return fmt.Errorf("catalog and audit paths must differ")
	}
	return nil
}

func writeJSON(path string, v any) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".catalog-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(v)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return os.Rename(f.Name(), path)
}
