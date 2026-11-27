package nfldata

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestAuditInjuryReports(t *testing.T) {
	dir := os.Getenv("NFLDATA_INJURY_AUDIT_DIR")
	if dir == "" {
		t.Skip("set NFLDATA_INJURY_AUDIT_DIR for full input validation")
	}
	f, err := os.Open(filepath.Join(dir, "games.csv"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := ReadSchedule(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	for year := 2009; year <= 2025; year++ {
		t.Run(fmt.Sprint(year), func(t *testing.T) {
			f, err := os.Open(filepath.Join(dir, fmt.Sprintf("injuries_%d.csv", year)))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			reports, err := s.ReadInjuryReports(f)
			if err != nil {
				t.Fatal(err)
			}
			teams := make(map[string]bool)
			for k := range reports.entries {
				teams[k.stint.Franchise] = true
			}
			if len(teams) != 32 {
				t.Fatalf("got %d teams, want 32", len(teams))
			}
		})
	}
}
