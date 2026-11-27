package nfldata

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func auditInput(t *testing.T, name string) *os.File {
	t.Helper()
	return auditInputNamed(t, name+".csv")
}

func auditInputNamed(t *testing.T, name string) *os.File {
	t.Helper()
	dir := os.Getenv("NFLDATA_AUDIT_DIR")
	if dir == "" {
		t.Skip("set NFLDATA_AUDIT_DIR for full local input validation")
	}
	f, err := os.Open(filepath.Join(dir, name))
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

func TestAuditOffense(t *testing.T) {
	s, err := ReadSchedule(auditInput(t, "schedules"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		count int
	}{{"player2000", 4874}, {"player2025", 6041}} {
		stints, err := s.ReadOffense(auditInput(t, tc.name))
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, g := range stints {
			n += len(g)
		}
		if n != tc.count {
			t.Errorf("%s: got %d lines, want %d", tc.name, n, tc.count)
		}
		if tc.name == "player2025" && (len(stints[StintKey{"00-0026158", 2025, "CLE"}]) == 0 || len(stints[StintKey{"00-0026158", 2025, "CIN"}]) == 0) {
			t.Error("missing a Joe Flacco stint")
		}
	}
}

func TestAuditKickers(t *testing.T) {
	s, err := ReadSchedule(auditInput(t, "schedules"))
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		name  string
		count int
	}{{"player2000", 534}, {"player2025", 543}} {
		stints, err := s.ReadKickers(auditInput(t, x.name))
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, games := range stints {
			for _, g := range games {
				n++
				if !g.MadeDistances.Complete || !g.MissedDistances.Complete || !g.BlockedDistances.Complete {
					t.Errorf("%s %s incomplete distances", g.GameID, g.PlayerID)
				}
			}
		}
		if n != x.count {
			t.Errorf("%s: got %d kicker lines, want %d", x.name, n, x.count)
		}
	}
}

func TestAuditDefense(t *testing.T) {
	s, err := ReadSchedule(auditInput(t, "schedules"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		year    string
		missing int
	}{{"2000", 4}, {"2025", 0}} {
		f := auditInputNamed(t, "pbp"+tc.year+".csv.gz")
		z, err := gzip.NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		lines, err := s.ReadDefense(auditInput(t, "team"+tc.year), z)
		z.Close()
		if err != nil {
			t.Fatal(err)
		}
		missingBox, missingTD := 0, 0
		for k, g := range lines {
			if g.Box == nil {
				missingBox++
			}
			if g.Touchdowns == nil {
				missingTD++
				t.Logf("PBP absent or final score mismatch: %+v", k)
			}
		}
		if missingBox != tc.missing || missingTD != tc.missing {
			t.Errorf("%s: missing box %d, missing TD evidence %d, want %d each", tc.year, missingBox, missingTD, tc.missing)
		}
	}
}
