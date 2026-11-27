package nfldata

import (
	"os"
	"path/filepath"
	"testing"
)

func auditInput(t *testing.T, name string) *os.File {
	t.Helper()
	dir := os.Getenv("NFLDATA_AUDIT_DIR")
	if dir == "" {
		t.Skip("set NFLDATA_AUDIT_DIR for full local input validation")
	}
	f, err := os.Open(filepath.Join(dir, name+".csv"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestAuditSchedule(t *testing.T) {
	s, err := ReadSchedule(auditInput(t, "schedules"))
	if err != nil {
		t.Fatal(err)
	}
	for year := 2000; year <= 2025; year++ {
		wantTeams, wantGames := 32, 256
		switch {
		case year < 2002:
			wantTeams, wantGames = 31, 248
		case year == 2022:
			wantGames = 271
		case year >= 2021:
			wantGames = 272
		}
		teams, games := 0, 0
		for key, lines := range s.byTeam {
			if key.season == year {
				teams++
				games += len(lines)
			}
		}
		if teams != wantTeams || games != 2*wantGames {
			t.Errorf("%d: %d teams %d team-games, want %d and %d", year, teams, games, wantTeams, wantGames*2)
		}
	}
}
