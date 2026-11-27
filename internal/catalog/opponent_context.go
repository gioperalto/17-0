package catalog

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/gioperalto/17-0/internal/nfldata"
)

// OpponentContextKey identifies a plan by season and canonical franchise code.
type OpponentContextKey struct {
	Season    int
	Franchise string
}

// OpponentContext is one planned matchup with the opponent's observed regular-
// season point differential (total, not per game) and its denominator.
// Designation is home/away for divisional slots only; it is not a physical venue.
type OpponentContext struct {
	Opponent          string `json:"opponent"`
	Designation       string `json:"designation,omitempty"`
	PointDifferential int64  `json:"point_differential"`
	CompletedGames    int    `json:"completed_games"`
}

// BuildOpponentContexts projects 17 matchup slots for every franchise-season
// from 2002 through 2025 using local games and published division standings CSVs.
// The plan can contain unplayed matchups; only completed regular-season games
// from the plan's season contribute margin observations. This builder does not
// change the draft catalog or assign weeks, sites or results.
func BuildOpponentContexts(games, divisionStandings io.Reader) (map[OpponentContextKey][]OpponentContext, error) {
	const first, last = 2002, 2025
	// Replay games.csv for the two different evidence projections.
	data, err := io.ReadAll(games)
	if err != nil {
		return nil, fmt.Errorf("games: %w", err)
	}
	rotations, err := nfldata.ReadRotations(bytes.NewReader(data), first, last)
	if err != nil {
		return nil, fmt.Errorf("rotations: %w", err)
	}
	schedule, err := nfldata.ReadSchedule(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("schedule: %w", err)
	}
	standings, err := nfldata.ReadDivisionStandings(divisionStandings, first, last-1)
	if err != nil {
		return nil, fmt.Errorf("standings: %w", err)
	}
	contexts := make(map[OpponentContextKey][]OpponentContext, 32*(last-first+1))
	for year := first; year <= last; year++ {
		for _, franchise := range slices.Sorted(maps.Keys(rotations[year])) {
			want := expectedCompletedGames(OpponentContextKey{year, franchise})
			if _, played := schedule.RegularSeasonMargin(year, franchise); played != want {
				return nil, fmt.Errorf("%d %s: %d completed games, want %d", year, franchise, played, want)
			}
			slots, err := nfldata.ModernOpponentPlan(year, franchise, rotations, standings)
			if err != nil {
				return nil, fmt.Errorf("opponent plan %d %s: %w", year, franchise, err)
			}
			plan, err := joinOpponentMargins(schedule, year, slots)
			if err != nil {
				return nil, fmt.Errorf("opponent plan %d %s: %w", year, franchise, err)
			}
			contexts[OpponentContextKey{year, franchise}] = plan
		}
	}
	return contexts, nil
}

func expectedCompletedGames(key OpponentContextKey) int {
	if key.Season < 2021 || (key.Season == 2022 && (key.Franchise == "BUF" || key.Franchise == "CIN")) {
		return 16
	}
	return 17
}

func joinOpponentMargins(schedule *nfldata.Schedule, year int, slots []nfldata.OpponentSlot) ([]OpponentContext, error) {
	plan := make([]OpponentContext, 0, len(slots))
	for _, slot := range slots {
		total, played := schedule.RegularSeasonMargin(year, slot.Opponent)
		if played == 0 {
			return nil, fmt.Errorf("no completed regular-season games for opponent %s", slot.Opponent)
		}
		plan = append(plan, OpponentContext{slot.Opponent, slot.Venue, total, played})
	}
	return plan, nil
}
