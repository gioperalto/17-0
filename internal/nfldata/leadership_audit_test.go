package nfldata

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestHistoricalLeadershipSeed(t *testing.T) {
	if _, err := ReadHistoricalLeadership(bytes.NewBufferString(leadershipGames)); err != nil {
		t.Fatal(err)
	}
}

func TestHistoricalLeadershipAudit(t *testing.T) {
	path := os.Getenv("LEADERSHIP_GAMES_CSV")
	if path == "" {
		t.Skip("set LEADERSHIP_GAMES_CSV to the pinned games.csv")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != "5cf67472d410197feacffa390a1c694f1a8e410305be02d4f6a2e13b117750b8" {
		t.Fatalf("unexpected schedule digest %s", got)
	}
	idx, err := ReadHistoricalLeadership(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	type coverage struct{ seasonAny, seasonAll, games int }
	var owner, personnel, coach coverage
	var sides, rawMulti, multi, interimSeasons, interimSides, corrected, allRoles int
	for year := 2002; year <= 2025; year++ {
		for franchise := range teamNames {
			l, ok := idx.Lookup(year, franchise)
			if !ok {
				t.Fatalf("missing %s %d", franchise, year)
			}
			if year >= 2021 && l.Games != 17 && !(year == 2022 && (franchise == "BUF" || franchise == "CIN") && l.Games == 16) || year < 2021 && l.Games != 16 {
				t.Fatalf("unexpected game count for %s %d: %d", franchise, year, l.Games)
			}
			sides += l.Games
			raw, names := map[string]bool{}, map[string]bool{}
			var o, p, c, i int
			for _, g := range l.Played {
				if g.ScheduleCoach == "" {
					t.Fatalf("missing raw coach on %s %s", franchise, g.GameID)
				}
				raw[g.ScheduleCoach] = true
				if g.Coach != "" {
					c++
					names[g.Coach] = true
				}
				if g.Owner.Name != "" {
					if g.Owner.Source == "" || g.Owner.Title == "" {
						t.Errorf("%s %s: owner missing title or source: %+v", franchise, g.GameID, g.Owner)
					}
					o++
				}
				if g.Personnel.Name != "" {
					p++
				}
				if g.InterimSource != "" {
					i++
				}
				if g.ScheduleCoach != g.Coach {
					corrected++
				}
			}
			for _, x := range []struct {
				n      int
				target *coverage
			}{{o, &owner}, {p, &personnel}, {c, &coach}} {
				x.target.games += x.n
				if x.n > 0 {
					x.target.seasonAny++
				}
				if x.n == l.Games {
					x.target.seasonAll++
				}
			}
			if o == l.Games && p == l.Games && c == l.Games {
				allRoles++
			}
			if len(raw) > 1 {
				rawMulti++
			}
			if len(names) > 1 {
				multi++
			}
			if i > 0 {
				interimSeasons++
				interimSides += i
			}
		}
	}
	t.Logf("%d franchise-seasons, %d team-game sides; coverage (seasons any/all, sides): coaches %+v, owners %+v, personnel %+v; all roles fully covered %d", len(idx.teams), sides, coach, owner, personnel, allRoles)
	t.Logf("multiple coaches: raw %d, enriched %d; verified interim: %d franchise-seasons, %d sides; corrected names: %d sides", rawMulti, multi, interimSeasons, interimSides, corrected)
	if len(idx.teams) != 768 || sides != 12446 || rawMulti != 38 {
		t.Fatal("unexpected pinned schedule totals")
	}
	if owner != (coverage{seasonAny: 768, seasonAll: 768, games: 12446}) {
		t.Errorf("controlling ownership coverage regressed: %+v", owner)
	}
	if multi != 48 || interimSeasons != 47 || interimSides != 323 || corrected != 87 {
		t.Fatal("unexpected enriched coaching totals")
	}
	cle, _ := idx.Lookup(2018, "CLE")
	if len(cle.Coaches) != 2 || cle.Coaches[0].Name != "Hue Jackson" || cle.Coaches[0].Games != 8 || cle.Coaches[1].Name != "Gregg Williams" || cle.Coaches[1].Games != 8 || cle.Coaches[1].InterimSource == "" {
		t.Fatalf("bad Cleveland 2018 coach split: %+v", cle.Coaches)
	}
	if len(cle.Owners) != 1 || cle.Owners[0].Name != "Dee and Jimmy Haslam" || len(cle.Personnel) != 1 || cle.Personnel[0].Name != "John Dorsey" {
		t.Fatalf("bad Cleveland 2018 leadership: %+v / %+v", cle.Owners, cle.Personnel)
	}
	for _, tc := range []struct {
		season                   int
		team, outgoing, incoming string
		firstGames               int
	}{
		{2002, "CLE", "Al Lerner", "Randy Lerner", 7},
		{2006, "KC", "Lamar Hunt", "Hunt family", 13},
		{2011, "OAK", "Al Davis", "Davis family", 4},
		{2012, "CLE", "Randy Lerner", "Dee and Jimmy Haslam", 7},
		{2013, "TEN", "Bud Adams", "Adams family", 7},
		{2014, "BUF", "Ralph Wilson trust", "Pegula family", 5},
		{2018, "HOU", "Bob McNair", "Janice McNair", 10},
		{2018, "SEA", "Paul Allen", "Paul G. Allen Trust", 6},
		{2019, "ARI", "Bill Bidwill", "Michael Bidwill", 4},
	} {
		t.Run(fmt.Sprintf("owner/%s/%d", tc.team, tc.season), func(t *testing.T) {
			l, ok := idx.Lookup(tc.season, tc.team)
			if !ok || len(l.Owners) != 2 {
				t.Fatalf("expected two controlling terms, got %+v", l.Owners)
			}
			for i, g := range l.Played {
				want := tc.incoming
				if i < tc.firstGames {
					want = tc.outgoing
				}
				if g.Owner.Name != want || g.Owner.Source == "" {
					t.Errorf("%s: got owner %+v, want %s with source", g.GameID, g.Owner, want)
				}
			}
		})
	}
	for _, tc := range []struct {
		season      int
		team, owner string
	}{
		{2003, "BAL", "Art Modell"},
		{2004, "BAL", "Steve Bisciotti"},
		{2008, "MIA", "Wayne Huizenga"},
		{2009, "MIA", "Stephen Ross"},
		{2012, "OAK", "Davis family"},
		{2011, "JAX", "Wayne and Delores Weaver and their partners"},
		{2012, "JAX", "Shad Khan"},
		{2013, "CLE", "Dee and Jimmy Haslam"},
		{2014, "TEN", "Adams family"},
		{2015, "TEN", "Amy Adams Strunk"},
		{2021, "DEN", "Pat Bowlen Trust"},
		{2022, "DEN", "Walton-Penner Family Ownership Group"},
		{2022, "WAS", "Dan Snyder-led ownership group"},
		{2023, "WAS", "Josh Harris-led ownership group"},
		{2024, "HOU", "Cal McNair"},
		{2025, "IND", "Carlie Irsay-Gordon"},
		{2025, "SF", "York family"},
	} {
		t.Run(fmt.Sprintf("full-season-owner/%s/%d", tc.team, tc.season), func(t *testing.T) {
			l, ok := idx.Lookup(tc.season, tc.team)
			if !ok || len(l.Owners) != 1 || l.Owners[0].Name != tc.owner {
				t.Fatalf("expected %s as sole controlling term, got %+v", tc.owner, l.Owners)
			}
			for _, g := range l.Played {
				if g.Owner.Name != tc.owner {
					t.Errorf("%s: got owner %+v, want %s", g.GameID, g.Owner, tc.owner)
				}
			}
		})
	}
	t.Run("Cleveland closing and continuity", func(t *testing.T) {
		sale, _ := idx.Lookup(2012, "CLE")
		next, _ := idx.Lookup(2013, "CLE")
		before, after := sale.Played[6], sale.Played[7]
		if before.Date.Format(time.DateOnly) != "2012-10-21" || after.Date.Format(time.DateOnly) != "2012-10-28" ||
			before.Owner.Until.Format(time.DateOnly) != "2012-10-25" || after.Owner.From.Format(time.DateOnly) != "2012-10-25" ||
			after.Owner != next.Played[0].Owner {
			t.Errorf("expected one Haslam term starting at the October 25 closing: before %+v, after %+v, next season %+v", before.Owner, after.Owner, next.Played[0].Owner)
		}
	})
	t.Run("Seattle undocumented interval", func(t *testing.T) {
		l, _ := idx.Lookup(2018, "SEA")
		before, after := l.Played[5], l.Played[6]
		if before.Date.Format(time.DateOnly) != "2018-10-14" || after.Date.Format(time.DateOnly) != "2018-10-28" ||
			before.Owner.Until.Format(time.DateOnly) != "2018-10-15" || after.Owner.From.Format(time.DateOnly) != "2018-10-24" {
			t.Errorf("expected Oct 14/28 games around undocumented Oct 15–23 interval: before %+v, after %+v", before, after)
		}
	})
	den, _ := idx.Lookup(2022, "DEN")
	if len(den.Coaches) != 2 || den.Coaches[1].Name != "Jerry Rosburg" || den.Coaches[1].Games != 2 || den.Played[16].Date.Year() != 2023 {
		t.Fatalf("bad Denver 2022 January split: %+v", den.Coaches)
	}
	t.Run("PersonnelTransitions", func(t *testing.T) { auditPersonnelTransitions(t, idx) })
	t.Run("LoomisSuspension", func(t *testing.T) { auditLoomisSuspension(t, idx) })
	t.Run("InterimBoundaries", func(t *testing.T) { auditAddedInterims(t, idx) })
	for _, tc := range []struct {
		team          string
		year, offset  int
		before, after string
	}{
		{"BUF", 2002, 0, "", "Tom Donahoe"},
		{"SEA", 2009, 11, "Tim Ruskell", "Ruston Webster"},
		{"TEN", 2022, 12, "Jon Robinson", "Ryan Cowden"},
		{"DET", 2020, 11, "Bob Quinn", ""},
		{"ARI", 2022, 13, "Steve Keim", "Quentin Harris and Adrian Wilson"},
		{"HOU", 2020, 4, "Bill O'Brien", "Jack Easterby"},
		{"JAX", 2020, 11, "David Caldwell", "Trent Baalke"},
		{"IND", 2009, 10, "Bill Polian", "Chris Polian"},
	} {
		t.Run(fmt.Sprintf("AddedPersonnel/%s/%d", tc.team, tc.year), func(t *testing.T) {
			l, ok := idx.Lookup(tc.year, tc.team)
			if !ok {
				t.Fatal("missing franchise-season")
			}
			for i, g := range l.Played {
				want := tc.after
				if i < tc.offset {
					want = tc.before
				}
				if g.Personnel.Name != want || want != "" && (g.Personnel.Source == "" || g.Personnel.Title == "") {
					t.Fatalf("%s got %+v; want %q", g.GameID, g.Personnel, want)
				}
			}
		})
	}
	ne, _ := idx.Lookup(2024, "NE")
	if len(ne.Personnel) != 1 || ne.Personnel[0].Title != "Executive Vice President of Player Personnel" {
		t.Fatalf("bad Patriots 2024 title: %+v", ne.Personnel)
	}
	if want := (coverage{seasonAny: 765, seasonAll: 753, games: 12322}); personnel != want {
		t.Errorf("personnel coverage: got %+v, want %+v", personnel, want)
	}
	for _, tc := range []struct {
		team, original, interim string
		originalGames           int
	}{
		{"NYG", "Brian Daboll", "Mike Kafka", 10},
		{"TEN", "Brian Callahan", "Mike McCoy", 6},
	} {
		t.Run(tc.team, func(t *testing.T) {
			leadership, _ := idx.Lookup(2025, tc.team)
			if len(leadership.Coaches) != 2 || leadership.Coaches[0].Name != tc.original || leadership.Coaches[0].Games != tc.originalGames || leadership.Coaches[1].Name != tc.interim || leadership.Coaches[1].Games != 17-tc.originalGames || leadership.Coaches[1].InterimSource == "" {
				t.Fatalf("wrong 2025 coaching split: %+v", leadership.Coaches)
			}
			for _, g := range leadership.Played[tc.originalGames:] {
				if g.ScheduleCoach != tc.original || g.Coach != tc.interim || g.InterimSource == "" {
					t.Fatalf("game %s lost raw or corrected coach", g.GameID)
				}
			}
		})
	}
}
