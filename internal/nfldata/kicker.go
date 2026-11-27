package nfldata

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

const kickerColumns = playerColumns + " fg_att fg_made fg_missed fg_blocked fg_made_list fg_missed_list fg_blocked_list pat_att pat_made pat_missed pat_blocked"

// Kicks keeps misses and blocks disjoint, as in the weekly source.
type Kicks struct{ Attempts, Made, Missed, Blocked int }

// Distances retains known yards in source order. Complete means one known
// distance per kick; a no-attempt category is complete with an empty slice.
type Distances struct {
	Yards    []int
	Complete bool
}

type KickerLine struct {
	PlayerGame
	FieldGoals, ExtraPoints                          Kicks
	MadeDistances, MissedDistances, BlockedDistances Distances
}

func kickDistances(raw string, count int) (Distances, error) {
	if missing(raw) {
		return Distances{Complete: count == 0}, nil
	}
	tokens := strings.Split(raw, ";")
	if len(tokens) != count {
		return Distances{}, fmt.Errorf("%d distances for %d kicks", len(tokens), count)
	}
	d := Distances{Complete: true}
	for _, s := range tokens {
		if missing(s) {
			d.Complete = false
			continue
		}
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 || n > 100 {
			return Distances{}, fmt.Errorf("invalid kick distance %q", s)
		}
		d.Yards = append(d.Yards, n)
	}
	return d, nil
}

func readKicks(r row, prefix string) (Kicks, error) {
	var counts [4]int
	for i, suffix := range []string{"att", "made", "missed", "blocked"} {
		n, err := nonnegative(r, prefix+"_"+suffix)
		if err != nil {
			return Kicks{}, err
		}
		counts[i] = n
	}
	remain := counts[0]
	for _, n := range counts[1:] {
		if n > remain {
			return Kicks{}, fmt.Errorf("game %q: inconsistent %s counts", r["game_id"], prefix)
		}
		remain -= n
	}
	if remain != 0 {
		return Kicks{}, fmt.Errorf("game %q: inconsistent %s counts", r["game_id"], prefix)
	}
	return Kicks{counts[0], counts[1], counts[2], counts[3]}, nil
}

func (s *Schedule) ReadKickers(r io.Reader) (map[StintKey][]KickerLine, error) {
	rows, err := readTable(r, kickerColumns)
	if err != nil {
		return nil, err
	}
	out := make(map[StintKey][]KickerLine)
	seen := make(map[struct {
		StintKey
		id string
	}]bool)
	for _, r := range rows {
		if r["season_type"] != "REG" || r["position"] != "K" {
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
		fg, err := readKicks(r, "fg")
		if err != nil {
			return nil, err
		}
		pat, err := readKicks(r, "pat")
		if err != nil {
			return nil, err
		}
		line := KickerLine{PlayerGame: p, FieldGoals: fg, ExtraPoints: pat}
		for i, d := range []*Distances{&line.MadeDistances, &line.MissedDistances, &line.BlockedDistances} {
			col := []string{"fg_made_list", "fg_missed_list", "fg_blocked_list"}[i]
			*d, err = kickDistances(r[col], []int{fg.Made, fg.Missed, fg.Blocked}[i])
			if err != nil {
				return nil, fmt.Errorf("game %q player %q %s: %w", g.GameID, p.PlayerID, col, err)
			}
		}
		if err := addPlayerLine(out, seen, k, g, line); err != nil {
			return nil, err
		}
	}
	sortStints(out, func(l KickerLine) int { return l.Week })
	return out, nil
}
