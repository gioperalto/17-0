package catalog_test

import (
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
)

func TestHistoricalSeasonContextLoad(t *testing.T) {
	path := os.Getenv("SEASON_CONTEXT_AUDIT")
	if path == "" {
		t.Skip("set SEASON_CONTEXT_AUDIT to the pinned season-context.json.gz")
	}
	const contextPin = "53ec715c53bbf5cfe62746ce30f0c502e742eb96217623282efae665a8f22c35"
	auditReleaseSeasonContext(t, path, contextPin, false)
}

func TestBundledRatedSeasonContextLoad(t *testing.T) {
	const pin = "76bf314944190d96ff657e4552211ad44cb78efbdd04aa8eb2b0e617ed807bf2"
	auditReleaseSeasonContext(t, "../../release/season-context-v2.json.gz", pin, true)
}

func auditReleaseSeasonContext(t *testing.T, path, contextPin string, rated bool) {
	t.Helper()
	const catalogPin = "22f963da8044478d25789a8a389a83788f023130e8302a51d33a0837b1eaa0eb"
	release, err := os.Open("../../release/catalog.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer release.Close()
	gz, err := gzip.NewReader(release)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	raw, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	seed := filepath.Join(t.TempDir(), "catalog.json")
	if err := os.WriteFile(seed, raw, 0600); err != nil {
		t.Fatal(err)
	}
	draftCatalog, err := catalog.Load("", seed, catalogPin)
	if err != nil {
		t.Fatal(err)
	}
	keys := draftCatalog.Keys()
	playable := slices.DeleteFunc(slices.Clone(keys), func(key catalog.TeamKey) bool { return key.Season < draft.FirstSeason })
	if len(playable) != 768 || len(keys) == len(playable) {
		t.Fatalf("unexpected catalog coverage: %d playable of %d keys", len(playable), len(keys))
	}
	idx, err := catalog.LoadSeasonContext(path, contextPin, playable)
	if err != nil {
		t.Fatal(err)
	}
	gaps, talentCount := 0, 0
	var ownershipEstimates, coachingEstimates, overallCount int
	var overallScores []float64
	var perfect []catalog.TeamKey
	for _, key := range keys {
		row, ok := idx.Lookup(key)
		if ok != (key.Season >= draft.FirstSeason) {
			t.Fatalf("unexpected coverage for %+v: %t", key, ok)
		}
		if !ok {
			continue
		}
		talent, ok := draft.FranchiseTalent(draftCatalog, key)
		if !ok || !(talent >= 0 && talent <= 100) {
			t.Fatalf("invalid historical talent for %+v: %v, %t", key, talent, ok)
		}
		talentCount++
		inputs := row.RatingInputs
		if (inputs != nil) != rated {
			t.Fatalf("wrong artifact rating coverage for %+v", key)
		}
		if inputs != nil {
			overall, ok := draft.FranchiseOverall(inputs.Ownership, talent, inputs.Coaching)
			if !ok || !(overall >= 0 && overall <= 100) {
				t.Fatalf("invalid Overall for %+v: %v, %t", key, overall, ok)
			}
			overallCount++
			display, ok := draft.FranchiseRatingsForDisplay(inputs.Ownership, talent, inputs.Coaching)
			shown := display.Overall
			if !ok || !(shown >= 45 && shown <= 100) {
				t.Fatalf("displayed Overall out of bounds for %+v: %v", key, shown)
			}
			overallScores = append(overallScores, shown)
			if shown == 100 {
				perfect = append(perfect, key)
			}
			if inputs.OwnershipEstimated {
				ownershipEstimates++
			}
			if inputs.CoachingEstimated {
				coachingEstimates++
			}
		}
		for _, stint := range row.Leadership.Personnel {
			if stint.Name == "" {
				gaps += stint.Games
			}
		}
	}
	wantGaps := 7332 // Frozen v1 release.
	if rated {
		wantGaps = 2778
	}
	if gaps != wantGaps {
		t.Fatalf("got %d unassigned personnel game sides, want %d", gaps, wantGaps)
	}
	if rated {
		if overallCount != len(playable) || ownershipEstimates != 67 || coachingEstimates != 234 {
			t.Fatalf("rated coverage: %d overall, %d ownership estimates, %d coaching estimates", overallCount, ownershipEstimates, coachingEstimates)
		}
		for _, tc := range []struct {
			key   catalog.TeamKey
			stint catalog.LeadershipStint
			coach bool
		}{
			{catalog.TeamKey{Season: 2002, Franchise: "BUF"}, catalog.LeadershipStint{Name: "Tom Donahoe", Games: 16}, false},
			{catalog.TeamKey{Season: 2024, Franchise: "NYJ"}, catalog.LeadershipStint{Name: "Jeff Ulbrich", Games: 12, Interim: true}, true},
		} {
			row, _ := idx.Lookup(tc.key)
			stints := row.Leadership.Personnel
			if tc.coach {
				stints = row.Leadership.Coaches
			}
			if !slices.ContainsFunc(stints, func(s catalog.LeadershipStint) bool {
				return s.Name == tc.stint.Name && s.Games == tc.stint.Games && s.Interim == tc.stint.Interim && s.Source != ""
			}) {
				t.Fatalf("missing new leadership evidence for %+v: %+v", tc.key, stints)
			}
		}
		t.Logf("verified %d complete franchise ratings, %d ownership estimates, %d coaching estimates", overallCount, ownershipEstimates, coachingEstimates)
		if len(perfect) < 2 || len(perfect) > len(playable)/20 {
			t.Fatalf("expected a small set of teams at 100 Overall, got %d", len(perfect))
		}
		slices.Sort(overallScores)
		n := len(overallScores)
		t.Logf("displayed Overall min %.1f, median %.1f, max %.1f; %d at 100: %v", overallScores[0], (overallScores[n/2-1]+overallScores[n/2])/2, overallScores[n-1], len(perfect), perfect)
	}
	for _, tc := range []struct {
		team, opponent string
		margin         int64
	}{{"BUF", "CIN", 96}, {"CIN", "BUF", 169}} {
		row, _ := idx.Lookup(catalog.TeamKey{Season: 2022, Franchise: tc.team})
		want := catalog.OpponentContext{Opponent: tc.opponent, CompletedGames: 16, PointDifferential: tc.margin}
		if row.CompletedGames != 16 || !slices.Contains(row.Opponents, want) {
			t.Fatalf("lost canceled matchup evidence for %s", tc.team)
		}
	}
	den, _ := idx.Lookup(catalog.TeamKey{Season: 2022, Franchise: "DEN"})
	if !slices.ContainsFunc(den.Leadership.Coaches, func(s catalog.LeadershipStint) bool {
		return s.Name == "Jerry Rosburg" && s.Interim && s.Source != "" && s.Games == 2
	}) {
		t.Fatal("lost sourced DEN interim stint")
	}
	t.Logf("loaded all %d playable keys from the pinned release catalog; scored %d historical talent lineups; retained %d unassigned personnel game sides", len(playable), talentCount, gaps)
}
