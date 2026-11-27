package nfldata

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

const offenseStats = "passing_yards passing_tds passing_interceptions passing_2pt_conversions carries rushing_yards rushing_tds rushing_2pt_conversions targets receptions receiving_yards receiving_tds receiving_2pt_conversions sack_fumbles_lost rushing_fumbles_lost receiving_fumbles_lost"
const offenseColumns = playerColumns + " " + offenseStats

// OffenseLine carries raw counting stats, not fantasy points or participation.
type OffenseLine struct {
	PlayerGame
	PassingYards, PassingTDs, PassingInterceptions, PassingTwoPoint      int
	Carries, RushingYards, RushingTDs, RushingTwoPoint                   int
	Targets, Receptions, ReceivingYards, ReceivingTDs, ReceivingTwoPoint int
	SackFumblesLost, RushingFumblesLost, ReceivingFumblesLost            int
}

func offensive(position string) bool {
	switch position {
	case "QB", "RB", "WR", "TE":
		return true
	}
	return false
}

func (s *Schedule) ReadOffense(r io.Reader) (map[StintKey][]OffenseLine, error) {
	rows, err := readTable(r, offenseColumns)
	if err != nil {
		return nil, err
	}
	out := make(map[StintKey][]OffenseLine)
	seen := make(map[struct {
		StintKey
		id string
	}]bool)
	cols := strings.Fields(offenseStats)
	for _, r := range rows {
		if r["season_type"] != "REG" || !offensive(r["position"]) {
			continue
		}
		g, err := s.weeklyGame(r)
		if err != nil {
			return nil, err
		}
		p, k, err := playerGame(r, g)
		if err != nil {
			return nil, err
		}
		var values [16]int
		for i, c := range cols {
			n, err := strconv.Atoi(r[c])
			if err != nil || (n < 0 && !strings.HasSuffix(c, "_yards")) {
				return nil, fmt.Errorf("game %q player %q: invalid %s %q", g.GameID, p.PlayerID, c, r[c])
			}
			values[i] = n
		}
		v := values
		line := OffenseLine{p, v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7], v[8], v[9], v[10], v[11], v[12], v[13], v[14], v[15]}
		if err := addPlayerLine(out, seen, k, g, line); err != nil {
			return nil, err
		}
	}
	sortStints(out, func(l OffenseLine) int { return l.Week })
	return out, nil
}
