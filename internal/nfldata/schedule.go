package nfldata

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// TeamIdentity separates a stable franchise key from its season-specific name.
type TeamIdentity struct{ Franchise, Name string }

// teamNames holds the current names, keyed by stable franchise code.
var teamNames = map[string]string{
	"ARI": "Arizona Cardinals", "ATL": "Atlanta Falcons", "BAL": "Baltimore Ravens", "BUF": "Buffalo Bills", "CAR": "Carolina Panthers", "CHI": "Chicago Bears", "CIN": "Cincinnati Bengals", "CLE": "Cleveland Browns", "DAL": "Dallas Cowboys", "DEN": "Denver Broncos", "DET": "Detroit Lions", "GB": "Green Bay Packers", "HOU": "Houston Texans", "IND": "Indianapolis Colts", "JAX": "Jacksonville Jaguars", "KC": "Kansas City Chiefs", "LA": "Los Angeles Rams", "LAC": "Los Angeles Chargers", "LV": "Las Vegas Raiders", "MIA": "Miami Dolphins", "MIN": "Minnesota Vikings", "NE": "New England Patriots", "NO": "New Orleans Saints", "NYG": "New York Giants", "NYJ": "New York Jets", "PHI": "Philadelphia Eagles", "PIT": "Pittsburgh Steelers", "SEA": "Seattle Seahawks", "SF": "San Francisco 49ers", "TB": "Tampa Bay Buccaneers", "TEN": "Tennessee Titans", "WAS": "Washington Commanders",
}

func canonicalTeamCode(code string) string {
	key := strings.ToUpper(strings.TrimSpace(code))
	switch key {
	case "STL", "LAR":
		key = "LA"
	case "OAK":
		key = "LV"
	case "SD", "SDG":
		key = "LAC"
	case "WSH", "WFT":
		key = "WAS"
	case "JAC":
		key = "JAX"
	}
	return key
}

// FranchiseDisplayName returns the current club name for a recognized code or
// alias, regardless of season. Unknown codes are returned as-is for display.
func FranchiseDisplayName(code string) string {
	if name, ok := teamNames[canonicalTeamCode(code)]; ok {
		return name
	}
	return code
}

// ResolveTeam accepts both historical and retroactively standardized codes.
func ResolveTeam(season int, code string) (TeamIdentity, error) {
	key := canonicalTeamCode(code)
	name, ok := teamNames[key]
	if !ok || season < 2000 || (key == "HOU" && season < 2002) {
		return TeamIdentity{}, fmt.Errorf("unknown team %q for season %d", code, season)
	}
	switch {
	case key == "LA" && season < 2016:
		name = "St. Louis Rams"
	case key == "LAC" && season < 2017:
		name = "San Diego Chargers"
	case key == "LV" && season < 2020:
		name = "Oakland Raiders"
	case key == "WAS" && season < 2020:
		name = "Washington Redskins"
	case key == "WAS" && season < 2022:
		name = "Washington Football Team"
	}
	return TeamIdentity{key, name}, nil
}

// TeamGame is one team's perspective on a completed regular-season game.
type TeamGame struct {
	GameID                   string
	Season, Week             int
	Team, Opponent           TeamIdentity
	PointsFor, PointsAgainst int
}

type teamSeason struct {
	season int
	team   string
}
type gameTeam struct{ id, team string }
type teamWeek struct {
	teamSeason
	week int
}

// Schedule includes completed games only, not a declaration that a season is complete.
type Schedule struct {
	byTeam map[teamSeason][]TeamGame
	byGame map[gameTeam]TeamGame
	byWeek map[teamWeek]TeamGame
}

func ReadSchedule(r io.Reader) (*Schedule, error) {
	rows, err := readTable(r, scheduleColumns)
	if err != nil {
		return nil, err
	}
	return scheduleFromRows(rows)
}

func scheduleFromRows(rows []row) (*Schedule, error) {
	s := &Schedule{make(map[teamSeason][]TeamGame), make(map[gameTeam]TeamGame), make(map[teamWeek]TeamGame)}
	ids := make(map[string]bool)
	for _, r := range rows {
		if r["game_type"] != "REG" {
			continue
		}
		year, err := nonnegative(r, "season")
		if err != nil {
			return nil, err
		}
		if year < 2000 {
			continue
		}
		if missing(r["away_score"]) || missing(r["home_score"]) {
			continue
		}
		week, err := nonnegative(r, "week")
		if err != nil || week == 0 {
			return nil, fmt.Errorf("game %q: invalid week %q", r["game_id"], r["week"])
		}
		id := r["game_id"]
		if missing(id) || ids[id] {
			return nil, fmt.Errorf("missing or duplicate game ID %q", id)
		}
		ids[id] = true
		away, err := ResolveTeam(year, r["away_team"])
		if err != nil {
			return nil, err
		}
		home, err := ResolveTeam(year, r["home_team"])
		if err != nil {
			return nil, err
		}
		if home == away {
			return nil, fmt.Errorf("game %q has same team on both sides", id)
		}
		as, err := nonnegative(r, "away_score")
		if err != nil {
			return nil, err
		}
		hs, err := nonnegative(r, "home_score")
		if err != nil {
			return nil, err
		}
		for _, g := range []TeamGame{{id, year, week, away, home, as, hs}, {id, year, week, home, away, hs, as}} {
			key := teamSeason{year, g.Team.Franchise}
			wk := teamWeek{key, week}
			if _, ok := s.byWeek[wk]; ok {
				return nil, fmt.Errorf("game %q duplicates %s %d week %d", id, key.team, year, week)
			}
			s.byWeek[wk] = g
			s.byTeam[key] = append(s.byTeam[key], g)
			s.byGame[gameTeam{id, key.team}] = g
		}
	}
	for _, games := range s.byTeam {
		sort.Slice(games, func(i, j int) bool { return games[i].Week < games[j].Week })
	}
	return s, nil
}

// RegularSeasonMargin returns total point differential and the number of
// completed regular-season games for a canonical franchise key. A zero game
// count means no evidence, not an average margin of zero. This method does not
// establish that the season is complete.
func (s *Schedule) RegularSeasonMargin(season int, franchise string) (total int64, played int) {
	games := s.byTeam[teamSeason{season, franchise}]
	for _, game := range games {
		total += int64(game.PointsFor) - int64(game.PointsAgainst)
	}
	return total, len(games)
}

// TeamGames returns a copy in week order for a canonical franchise key.
func (s *Schedule) TeamGames(season int, franchise string) []TeamGame {
	return append([]TeamGame(nil), s.byTeam[teamSeason{season, franchise}]...)
}

// Season returns a schedule scoped to one season and its team-games, ordered
// by franchise and then week. Use it to join individual season assets.
func (s *Schedule) Season(year int) (*Schedule, []TeamGame) {
	out := &Schedule{make(map[teamSeason][]TeamGame), make(map[gameTeam]TeamGame), make(map[teamWeek]TeamGame)}
	var teams []string
	for key, games := range s.byTeam {
		if key.season != year {
			continue
		}
		teams = append(teams, key.team)
		out.byTeam[key] = games
		for _, g := range games {
			out.byWeek[teamWeek{key, g.Week}] = g
			out.byGame[gameTeam{g.GameID, key.team}] = g
		}
	}
	sort.Strings(teams)
	var games []TeamGame
	for _, team := range teams {
		games = append(games, out.byTeam[teamSeason{year, team}]...)
	}
	return out, games
}

func missing(s string) bool { return s == "" || s == "NA" }

func nonnegative(r row, column string) (int, error) {
	n, err := strconv.Atoi(r[column])
	if err != nil || n < 0 {
		return 0, fmt.Errorf("game %q: invalid %s %q", r["game_id"], column, r[column])
	}
	return n, nil
}
