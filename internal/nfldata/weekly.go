package nfldata

import (
	"fmt"
	"sort"
)

// StintKey groups one player's games with one franchise in one season.
// A player who leaves and returns to the same franchise has one group.
type StintKey struct {
	PlayerID  string
	Season    int
	Franchise string
}

type PlayerGame struct {
	TeamGame
	PlayerID, Name, Position string
}

func (s *Schedule) weeklyGame(r row) (TeamGame, error) {
	season, err := nonnegative(r, "season")
	if err != nil {
		return TeamGame{}, err
	}
	week, err := nonnegative(r, "week")
	if err != nil {
		return TeamGame{}, err
	}
	team, err := ResolveTeam(season, r["team"])
	if err != nil {
		return TeamGame{}, err
	}
	opp, err := ResolveTeam(season, r["opponent_team"])
	if err != nil {
		return TeamGame{}, err
	}
	g, ok := s.byGame[gameTeam{r["game_id"], team.Franchise}]
	if !ok || g.Season != season || g.Week != week || g.Opponent != opp {
		return TeamGame{}, fmt.Errorf("weekly row %q %s %d week %d vs %s does not match completed schedule", r["game_id"], team.Franchise, season, week, opp.Franchise)
	}
	return g, nil
}

func playerGame(r row, g TeamGame) (PlayerGame, StintKey, error) {
	id := r["player_id"]
	if missing(id) {
		return PlayerGame{}, StintKey{}, fmt.Errorf("game %q: missing player ID", g.GameID)
	}
	return PlayerGame{g, id, r["player_display_name"], r["position"]}, StintKey{id, g.Season, g.Team.Franchise}, nil
}

func addPlayerLine[T any](out map[StintKey][]T, seen map[struct {
	StintKey
	id string
}]bool, k StintKey, g TeamGame, line T) error {
	key := struct {
		StintKey
		id string
	}{k, g.GameID}
	if seen[key] {
		return fmt.Errorf("duplicate player-game: %+v", key)
	}
	seen[key] = true
	out[k] = append(out[k], line)
	return nil
}

func sortStints[T any](out map[StintKey][]T, week func(T) int) {
	for _, g := range out {
		sort.Slice(g, func(i, j int) bool { return week(g[i]) < week(g[j]) })
	}
}
