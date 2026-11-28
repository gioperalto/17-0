package catalog

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/gioperalto/17-0/internal/nfldata"
)

func TestAssembleSeasonContextsRejectsInvalidLeadershipJoin(t *testing.T) {
	idx, err := nfldata.ReadLeadership(strings.NewReader(`game_id,season,game_type,week,away_team,away_score,home_team,home_score,gameday,away_coach,home_coach
fixture,2022,REG,1,BUF,10,CIN,13,2022-09-10,A,B
`), strings.NewReader("franchise,role,name,title,first_season,last_season,from,until,source\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ franchise, want string }{
		{"MIA", "missing leadership"},
		{"BUF", "1 leadership games, want 16"},
	} {
		t.Run(tc.franchise, func(t *testing.T) {
			plans := map[OpponentContextKey][]OpponentContext{{2022, tc.franchise}: make([]OpponentContext, 17)}
			got, err := assembleSeasonContexts(plans, idx)
			if err == nil || !strings.Contains(err.Error(), tc.want) || len(got.Seasons) != 0 {
				t.Fatalf("expected no artifact and %q, got %+v, %v", tc.want, got, err)
			}
		})
	}
}

func TestHistoricalRatedSeasonContextArtifact(t *testing.T) {
	games := pinnedOpponentInput(t, "NFLDATA_ROTATION_AUDIT", "5cf67472d410197feacffa390a1c694f1a8e410305be02d4f6a2e13b117750b8")
	standings := pinnedOpponentInput(t, "NFLDATA_STANDINGS_AUDIT", "83c32db289bb11de3355475769154bb2d5cf92ebad5be55c466519f198ccb6fa")
	artifact, err := BuildRatedSeasonContextArtifact(bytes.NewReader(games), bytes.NewReader(standings))
	if err != nil {
		t.Fatal(err)
	}
	if artifact.Version != 2 || len(artifact.Seasons) != 768 {
		t.Fatalf("unexpected version or coverage: %d, %d", artifact.Version, len(artifact.Seasons))
	}
	keyset := make([]TeamKey, 0, len(artifact.Seasons))
	for _, row := range artifact.Seasons {
		keyset = append(keyset, TeamKey{row.Season, row.Franchise})
	}
	path, pin := writeContext(t, contextGzip(t, contextJSON(t, artifact)))
	idx, err := LoadSeasonContext(path, pin, keyset)
	if err != nil {
		t.Fatal(err)
	}
	var ownersEstimated, coachesEstimated int
	for i, key := range keyset {
		row, ok := idx.Lookup(key)
		if !ok || row.RatingInputs == nil || !reflect.DeepEqual(row, artifact.Seasons[i]) {
			t.Fatalf("ratings did not round-trip for %+v", key)
		}
		if row.RatingInputs.OwnershipEstimated {
			ownersEstimated++
		}
		if row.RatingInputs.CoachingEstimated {
			coachesEstimated++
		}
		if key.Season == 2002 && *row.RatingInputs != (SeasonRatingInputs{Ownership: 50, Coaching: 50, OwnershipEstimated: true, CoachingEstimated: true}) {
			t.Fatalf("no-history score is not neutral for %+v", key)
		}
	}
	if ownersEstimated != 67 || coachesEstimated != 227 {
		t.Fatalf("unexpected estimate coverage: ownership %d, coaching %d", ownersEstimated, coachesEstimated)
	}
	t.Logf("round-tripped %d v2 contexts (%d Ownership and %d Coaching estimates)", len(keyset), ownersEstimated, coachesEstimated)
}

func TestHistoricalSeasonContextArtifact(t *testing.T) {
	games := pinnedOpponentInput(t, "NFLDATA_ROTATION_AUDIT", "5cf67472d410197feacffa390a1c694f1a8e410305be02d4f6a2e13b117750b8")
	standings := pinnedOpponentInput(t, "NFLDATA_STANDINGS_AUDIT", "83c32db289bb11de3355475769154bb2d5cf92ebad5be55c466519f198ccb6fa")
	build := func() (SeasonContextArtifact, []byte) {
		t.Helper()
		artifact, err := BuildSeasonContextArtifact(bytes.NewReader(games), bytes.NewReader(standings))
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(artifact)
		if err != nil {
			t.Fatal(err)
		}
		return artifact, data
	}
	artifact, data := build()
	_, again := build()
	if !bytes.Equal(data, again) {
		t.Fatal("artifact builds produced different bytes")
	}
	var decoded SeasonContextArtifact
	if err := json.Unmarshal(data, &decoded); err != nil || !reflect.DeepEqual(artifact, decoded) {
		t.Fatalf("artifact did not round-trip: %v", err)
	}
	if decoded.Version != 1 || len(decoded.Seasons) != 768 {
		t.Fatalf("artifact version %d, %d seasons", decoded.Version, len(decoded.Seasons))
	}
	clubs := strings.Fields("ARI ATL BAL BUF CAR CHI CIN CLE DAL DEN DET GB HOU IND JAX KC LA LAC LV MIA MIN NE NO NYG NYJ PHI PIT SEA SF TB TEN WAS")
	var gaps, canceled, interims int
	for i, row := range decoded.Seasons {
		if row.Season != 2002+i/len(clubs) || row.Franchise != clubs[i%len(clubs)] || len(row.Opponents) != 17 {
			t.Fatalf("row %d: wrong key or plan length: %d %s: %d", i, row.Season, row.Franchise, len(row.Opponents))
		}
		wantPlayed := 17
		if row.Season < 2021 || row.Season == 2022 && (row.Franchise == "BUF" || row.Franchise == "CIN") {
			wantPlayed = 16
		}
		if row.CompletedGames != wantPlayed {
			t.Fatalf("%d %s: got %d completed games, want %d", row.Season, row.Franchise, row.CompletedGames, wantPlayed)
		}
		for _, role := range [][]LeadershipStint{row.Leadership.Owners, row.Leadership.Personnel, row.Leadership.Coaches} {
			var played int
			for _, stint := range role {
				played += stint.Games
			}
			if played != wantPlayed {
				t.Fatalf("%d %s: role covers %d games, want %d", row.Season, row.Franchise, played, wantPlayed)
			}
		}
		for _, stint := range row.Leadership.Personnel {
			if stint.Name == "" {
				gaps += stint.Games
			}
		}
		if row.Season == 2022 && row.Franchise == "DEN" {
			for _, stint := range row.Leadership.Coaches {
				if stint.Name == "Jerry Rosburg" && stint.Interim && stint.Source != "" && stint.Games == 2 {
					interims++
				}
			}
		}
		if row.Season == 2022 && row.Franchise == "BUF" {
			for _, slot := range row.Opponents {
				if slot == (OpponentContext{"CIN", "", 96, 16}) {
					canceled++
				}
			}
		}
	}
	if gaps != 7332 || canceled != 1 || interims != 1 {
		t.Fatalf("lost evidence: %d unassigned personnel game sides, %d canceled BUF–CIN slots, %d verified DEN interim stints", gaps, canceled, interims)
	}
	t.Logf("verified %d sorted contexts, 17 slots each and %d unassigned personnel game sides; %d JSON bytes", len(decoded.Seasons), gaps, len(data))
}
