package nfldata

import (
	"fmt"
	"io"
	"strings"
)

const defenseStats = "def_sacks def_interceptions fumble_recovery_opp def_safeties def_punt_blocks def_pat_blocks def_fg_blocks"
const defenseColumns = teamColumns + " " + defenseStats
const playColumns = "game_id play_id season season_type home_team away_team total_home_score total_away_score touchdown td_team posteam punt_attempt kickoff_attempt field_goal_attempt return_touchdown return_team"

type GameTeamKey struct{ GameID, Franchise string }

type DefenseBox struct {
	Sacks, Interceptions, OpponentFumbleRecoveries, Safeties int
	PuntBlocks, ExtraPointBlocks, FieldGoalBlocks            int
}

type DefenseTouchdowns struct{ Defense, PuntReturn, KickoffReturn, OtherKickPlay int }

// DefenseLine keeps scoreboard points against (all units) separate from
// source-specific evidence. Nil means absent, not zero.
type DefenseLine struct {
	TeamGame
	Box        *DefenseBox
	Touchdowns *DefenseTouchdowns
}

func (s *Schedule) ReadDefense(teamCSV, playCSV io.Reader) (map[GameTeamKey]DefenseLine, error) {
	weekly, err := readTable(teamCSV, defenseColumns)
	if err != nil {
		return nil, err
	}
	out := make(map[GameTeamKey]DefenseLine)
	// Limit output to seasons observed in either supplied feed; callers should
	// pass both files for the requested season(s), not a whole-season schedule alone.
	seasons := make(map[int]bool)
	for _, r := range weekly {
		if r["season_type"] != "REG" {
			continue
		}
		g, err := s.weeklyGame(r)
		if err != nil {
			return nil, err
		}
		k := GameTeamKey{g.GameID, g.Team.Franchise}
		if _, ok := out[k]; ok {
			return nil, fmt.Errorf("duplicate defense box %+v", k)
		}
		var v [7]int
		for i, col := range strings.Fields(defenseStats) {
			v[i], err = nonnegative(r, col)
			if err != nil {
				return nil, err
			}
		}
		out[k] = DefenseLine{TeamGame: g, Box: &DefenseBox{v[0], v[1], v[2], v[3], v[4], v[5], v[6]}}
		seasons[g.Season] = true
	}
	plays, err := readTable(playCSV, playColumns)
	if err != nil {
		return nil, err
	}
	seen := make(map[struct {
		game string
		play int
	}]bool)
	type score struct {
		play, home, away int
		checked          bool
	}
	finals := make(map[string]score)
	unattributed := make(map[string]bool)
	totals := make(map[GameTeamKey]DefenseTouchdowns)
	for _, r := range plays {
		if r["season_type"] != "REG" {
			continue
		}
		id := r["game_id"]
		year, err := nonnegative(r, "season")
		if err != nil {
			return nil, err
		}
		home, err := ResolveTeam(year, r["home_team"])
		if err != nil {
			return nil, err
		}
		away, err := ResolveTeam(year, r["away_team"])
		if err != nil {
			return nil, err
		}
		g, ok := s.byGame[gameTeam{id, home.Franchise}]
		if !ok || g.Season != year || g.Opponent != away {
			return nil, fmt.Errorf("play game %q does not match completed schedule", id)
		}
		seasons[year] = true
		play, err := nonnegative(r, "play_id")
		if err != nil {
			return nil, err
		}
		key := struct {
			game string
			play int
		}{id, play}
		if seen[key] {
			return nil, fmt.Errorf("duplicate play %+v", key)
		}
		seen[key] = true
		if last, ok := finals[id]; !ok || play > last.play {
			hs, he := nonnegative(r, "total_home_score")
			as, ae := nonnegative(r, "total_away_score")
			finals[id] = score{play, hs, as, he == nil && ae == nil && hs == g.PointsFor && as == g.PointsAgainst}
		}
		if r["touchdown"] != "1" {
			continue
		}
		td, err := ResolveTeam(year, r["td_team"])
		if err != nil {
			return nil, err
		}
		if td != home && td != away {
			return nil, fmt.Errorf("game %q: touchdown credited to nonparticipant %s", id, td.Franchise)
		}
		k := GameTeamKey{id, td.Franchise}
		d := totals[k]
		punt, kick, fg := r["punt_attempt"] == "1", r["kickoff_attempt"] == "1", r["field_goal_attempt"] == "1"
		if punt || kick || fg {
			if (punt || kick) && r["return_touchdown"] == "1" {
				if missing(r["return_team"]) {
					// The final score alone cannot resolve the return attribution.
					unattributed[id] = true
					continue
				}
				ret, err := ResolveTeam(year, r["return_team"])
				if err != nil {
					return nil, err
				}
				if punt && kick {
					return nil, fmt.Errorf("game %q play %d: ambiguous return TD", id, play)
				}
				// The initial return team may fumble; credit the scorer, not the returner.
				if ret != td {
					d.OtherKickPlay++
				} else if punt {
					d.PuntReturn++
				} else {
					d.KickoffReturn++
				}
			} else {
				d.OtherKickPlay++
			}
		} else {
			possession, err := ResolveTeam(year, r["posteam"])
			if err != nil {
				return nil, err
			}
			if possession != home && possession != away {
				return nil, fmt.Errorf("game %q: invalid possession team", id)
			}
			if possession != td {
				d.Defense++
			}
		}
		totals[k] = d
	}
	for _, g := range s.byGame {
		if !seasons[g.Season] {
			continue
		}
		k := GameTeamKey{g.GameID, g.Team.Franchise}
		line := out[k]
		line.TeamGame = g
		if finals[g.GameID].checked && !unattributed[g.GameID] {
			d := totals[k]
			line.Touchdowns = &d
		}
		out[k] = line
	}
	return out, nil
}
