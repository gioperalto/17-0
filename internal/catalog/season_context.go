package catalog

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/gioperalto/17-0/internal/nfldata"
)

// SeasonContextArtifact is a versioned offline projection, separate from the
// draft catalog. Seasons are ordered by (season, canonical franchise code).
type SeasonContextArtifact struct {
	Version int             `json:"version"`
	Seasons []SeasonContext `json:"seasons"`
}

type SeasonContext struct {
	Season         int                 `json:"season"`
	Franchise      string              `json:"franchise"`
	CompletedGames int                 `json:"completed_games"`
	Opponents      []OpponentContext   `json:"opponents"`
	Leadership     LeadershipSummary   `json:"leadership"`
	RatingInputs   *SeasonRatingInputs `json:"rating_inputs,omitempty"`
}

// SeasonRatingInputs are derived historical display inputs, not odds or a draft rating.
type SeasonRatingInputs struct {
	Ownership          float64 `json:"ownership"`
	Coaching           float64 `json:"coaching"`
	OwnershipEstimated bool    `json:"ownership_estimated"`
	CoachingEstimated  bool    `json:"coaching_estimated"`
}

// BuildSeasonContextArtifact joins the modern opponent plans to historical
// leadership summaries using the same local schedule bytes for both projections.
func BuildSeasonContextArtifact(games, divisionStandings io.Reader) (SeasonContextArtifact, error) {
	return buildSeasonContextArtifact(games, divisionStandings, false)
}

// BuildRatedSeasonContextArtifact adds derived display inputs, without shipping game evidence.
func BuildRatedSeasonContextArtifact(games, divisionStandings io.Reader) (SeasonContextArtifact, error) {
	return buildSeasonContextArtifact(games, divisionStandings, true)
}

func buildSeasonContextArtifact(games, divisionStandings io.Reader, rated bool) (SeasonContextArtifact, error) {
	data, err := io.ReadAll(games)
	if err != nil {
		return SeasonContextArtifact{}, fmt.Errorf("games: %w", err)
	}
	plans, err := BuildOpponentContexts(bytes.NewReader(data), divisionStandings)
	if err != nil {
		return SeasonContextArtifact{}, fmt.Errorf("opponents: %w", err)
	}
	leaders, err := nfldata.ReadHistoricalLeadership(bytes.NewReader(data))
	if err != nil {
		return SeasonContextArtifact{}, err
	}
	artifact, err := assembleSeasonContexts(plans, leaders)
	if err != nil || !rated {
		return artifact, err
	}
	for i := range artifact.Seasons {
		row := &artifact.Seasons[i]
		projection, err := leaders.ProjectLeadership(row.Season, row.Franchise)
		if err != nil {
			return SeasonContextArtifact{}, fmt.Errorf("%d %s: rating inputs: %w", row.Season, row.Franchise, err)
		}
		row.RatingInputs = &SeasonRatingInputs{
			Ownership: projection.Ownership.Score, Coaching: projection.Coaching.Score,
			OwnershipEstimated: projection.Ownership.Estimated, CoachingEstimated: projection.Coaching.Estimated,
		}
	}
	artifact.Version = 2
	return artifact, nil
}

func assembleSeasonContexts(plans map[OpponentContextKey][]OpponentContext, leaders *nfldata.LeadershipIndex) (SeasonContextArtifact, error) {
	keys := slices.SortedFunc(maps.Keys(plans), func(a, b OpponentContextKey) int {
		return cmp.Or(cmp.Compare(a.Season, b.Season), cmp.Compare(a.Franchise, b.Franchise))
	})
	rows := make([]SeasonContext, 0, len(keys))
	for _, key := range keys {
		team, ok := leaders.Lookup(key.Season, key.Franchise)
		if !ok {
			return SeasonContextArtifact{}, fmt.Errorf("%d %s: missing leadership join", key.Season, key.Franchise)
		}
		if want := expectedCompletedGames(key); len(team.Played) != want {
			return SeasonContextArtifact{}, fmt.Errorf("%d %s: %d leadership games, want %d", key.Season, key.Franchise, len(team.Played), want)
		}
		rows = append(rows, SeasonContext{
			Season: key.Season, Franchise: key.Franchise, CompletedGames: len(team.Played),
			Opponents: plans[key], Leadership: SummarizeLeadership(team),
		})
	}
	return SeasonContextArtifact{Version: 1, Seasons: rows}, nil
}
