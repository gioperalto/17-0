package nfldata

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestReadDivisionStandingsRejectsRankOutsideDivision(t *testing.T) {
	data := "season,team,conf,division,div_rank\n2023,BUF,AFC,AFC East,5\n"
	if got, err := ReadDivisionStandings(strings.NewReader(data), 2023, 2023); got != nil || err == nil || !strings.Contains(err.Error(), "div_rank") {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestHistoricalDivisionStandings(t *testing.T) {
	standingsFile, gamesFile := os.Getenv("NFLDATA_STANDINGS_AUDIT"), os.Getenv("NFLDATA_ROTATION_AUDIT")
	if standingsFile == "" || gamesFile == "" {
		t.Skip("set NFLDATA_STANDINGS_AUDIT and NFLDATA_ROTATION_AUDIT")
	}
	b, err := os.ReadFile(standingsFile)
	if err != nil {
		t.Fatal(err)
	}
	if sum := fmt.Sprintf("%x", sha256.Sum256(b)); sum != "83c32db289bb11de3355475769154bb2d5cf92ebad5be55c466519f198ccb6fa" {
		t.Fatalf("unrecognized standings SHA-256: %s", sum)
	}
	all, err := ReadDivisionStandings(strings.NewReader(string(b)), 2002, 2025)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(gamesFile)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rotations, err := ReadRotations(f, 2002, 2025)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for year, teams := range rotations {
		for team, r := range teams {
			n++
			line, ok := all[year][team]
			if !ok {
				t.Fatalf("missing %d %s", year, team)
			}
			for _, peer := range r.Division {
				if all[year][peer].Division != line.Division {
					t.Fatalf("different divisions in %d for %s and %s", year, team, peer)
				}
			}
		}
	}
	if n != 768 || all[2022]["BUF"].Rank != 1 || all[2022]["CIN"].Rank != 1 {
		t.Fatalf("coverage or 2022 ranks incorrect: %d", n)
	}
	t.Logf("validated %d franchise-seasons against observed schedule divisions", n)
}
