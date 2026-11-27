package nfldata

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLeadTermsRejectOverlapAcrossEvidenceFiles(t *testing.T) {
	const term = "CLE,personnel,Executive,General Manager,2018,2018,,,https://example.org/source\n"
	a := strings.NewReader(termsHeader + term)
	b := strings.NewReader(termsHeader + term)
	if _, err := readLeadTerms(a, b); err == nil || !strings.Contains(err.Error(), "overlapping personnel appointments") {
		t.Fatalf("expected a cross-file overlap error; got %v", err)
	}
}

func auditPersonnelTransitions(t *testing.T, idx *LeadershipIndex) {
	t.Helper()
	type stint struct {
		name, title string
		games       int
	}
	const gm = "General Manager"
	for _, tc := range []struct {
		team   string
		year   int
		stints []stint
	}{
		{"ATL", 2020, []stint{{"Thomas Dimitroff", gm, 5}, {"", "", 11}}},
		{"NYG", 2017, []stint{{"Jerry Reese", gm, 12}, {"Kevin Abrams", "Interim General Manager", 3}, {"Dave Gettleman", "Senior Vice President and General Manager", 1}}},
		{"LAC", 2023, []stint{{"Tom Telesco", gm, 14}, {"JoJo Wooden", "Interim General Manager", 3}}},
		{"NO", 2002, []stint{{"Mickey Loomis", gm, 16}}},
		{"NO", 2003, []stint{{"Mickey Loomis", "Executive Vice President/General Manager", 16}}},
		{"NO", 2011, []stint{{"Mickey Loomis", "Executive Vice President/General Manager", 16}}},
		{"NO", 2012, []stint{{"", "", 8}, {"Mickey Loomis", "Executive Vice President/General Manager", 8}}},
		{"NO", 2013, []stint{{"Mickey Loomis", "Executive Vice President/General Manager", 16}}},
		{"PIT", 2010, []stint{{"Kevin Colbert", "Director of Football Operations", 16}}},
		{"PIT", 2011, []stint{{"Kevin Colbert", gm, 16}}},
		{"STL", 2015, []stint{{"Les Snead", gm, 16}}},
		{"LAR", 2016, []stint{{"Les Snead", gm, 16}}},
		{"CAR", 2020, []stint{{"Marty Hurney", gm, 14}, {"", "", 2}}},
	} {
		leadership, ok := idx.Lookup(tc.year, tc.team)
		if !ok {
			t.Fatalf("missing %s %d", tc.team, tc.year)
		}
		var got []stint
		for _, game := range leadership.Played {
			p := game.Personnel
			if p.Name != "" && p.Source == "" {
				t.Errorf("%s: missing personnel source", game.GameID)
			}
			if n := len(got); n != 0 && got[n-1].name == p.Name && got[n-1].title == p.Title {
				got[n-1].games++
			} else {
				got = append(got, stint{p.Name, p.Title, 1})
			}
		}
		if !slices.Equal(got, tc.stints) {
			t.Errorf("%s %d personnel stints: got %+v, want %+v", tc.team, tc.year, got, tc.stints)
		}
	}
}

func auditLoomisSuspension(t *testing.T, idx *LeadershipIndex) {
	t.Helper()
	prior, ok := idx.Lookup(2011, "NO")
	if !ok || len(prior.Personnel) != 1 {
		t.Fatalf("missing pre-suspension Saints personnel term: %+v", prior.Personnel)
	}
	if got := prior.Personnel[0].Until.Format(time.DateOnly); got != "2012-09-03" {
		t.Errorf("Loomis's pre-suspension term ends %s, want 2012-09-03 (exclusive)", got)
	}
	saints, ok := idx.Lookup(2012, "NO")
	if !ok || len(saints.Played) != 16 {
		t.Fatalf("want 16 played Saints games in 2012, got %d", len(saints.Played))
	}
	for _, boundary := range []struct {
		index int
		date  string
	}{{0, "2012-09-09"}, {7, "2012-11-05"}, {8, "2012-11-11"}} {
		if got := saints.Played[boundary.index].Date.Format(time.DateOnly); got != boundary.date {
			t.Errorf("Saints game %d played %s, want %s", boundary.index+1, got, boundary.date)
		}
	}
	if got := saints.Played[8].Personnel.From.Format(time.DateOnly); got != "2012-11-06" {
		t.Errorf("Loomis's return term starts %s, want 2012-11-06 (inclusive)", got)
	}
}
