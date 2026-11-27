package nfldata

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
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
	cle, _ := idx.Lookup(2018, "CLE")
	if len(cle.Coaches) != 2 || cle.Coaches[0].Name != "Hue Jackson" || cle.Coaches[0].Games != 8 || cle.Coaches[1].Name != "Gregg Williams" || cle.Coaches[1].Games != 8 || cle.Coaches[1].InterimSource == "" {
		t.Fatalf("bad Cleveland 2018 coach split: %+v", cle.Coaches)
	}
	if len(cle.Owners) != 1 || cle.Owners[0].Name != "Dee and Jimmy Haslam" || len(cle.Personnel) != 1 || cle.Personnel[0].Name != "John Dorsey" {
		t.Fatalf("bad Cleveland 2018 leadership: %+v / %+v", cle.Owners, cle.Personnel)
	}
	sale, _ := idx.Lookup(2012, "CLE")
	if len(sale.Owners) != 2 || sale.Played[6].Owner.Name != "Randy Lerner" || sale.Played[7].Owner.Name != "Jimmy Haslam" {
		t.Fatal("bad Cleveland 2012 ownership split")
	}
	den, _ := idx.Lookup(2022, "DEN")
	if len(den.Coaches) != 2 || den.Coaches[1].Name != "Jerry Rosburg" || den.Coaches[1].Games != 2 || den.Played[16].Date.Year() != 2023 {
		t.Fatalf("bad Denver 2022 January split: %+v", den.Coaches)
	}
	t.Run("PersonnelTransitions", func(t *testing.T) { auditPersonnelTransitions(t, idx) })
	t.Run("LoomisSuspension", func(t *testing.T) { auditLoomisSuspension(t, idx) })
	ne, _ := idx.Lookup(2024, "NE")
	if len(ne.Personnel) != 1 || ne.Personnel[0].Title != "Executive Vice President of Player Personnel" {
		t.Fatalf("bad Patriots 2024 title: %+v", ne.Personnel)
	}
	if want := (coverage{seasonAny: 316, seasonAll: 312, games: 5114}); personnel != want {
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
