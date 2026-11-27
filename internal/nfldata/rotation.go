package nfldata

import (
	"fmt"
	"io"
	"maps"
	"slices"
)

// Rotation identifies the three relevant divisions from the observed schedule.
// Each division is sorted by canonical franchise code. It does not add games
// to the historical feed or specify any simulated game result.
type Rotation struct {
	Division, SameConference, OtherConference [4]string
	InferredSameConference                    bool
}

type rotationEvidence struct {
	opponents map[string]int
	rivals    map[string]int
}

// ReadRotations derives historical rotations from completed regular-season rows.
// Every year in the requested range must contain all 32 post-realignment teams.
func ReadRotations(r io.Reader, first, last int) (map[int]map[string]Rotation, error) {
	if first < 2002 || last < first || last > 9999 {
		return nil, fmt.Errorf("invalid rotation season range")
	}
	rows, err := readTable(r, "game_id season game_type home_team away_team home_score away_score div_game")
	if err != nil {
		return nil, err
	}
	byYear := map[int]map[string]*rotationEvidence{}
	ids := map[string]bool{}
	for _, row := range rows {
		if row["game_type"] != "REG" || missing(row["home_score"]) || missing(row["away_score"]) {
			continue
		}
		year, err := nonnegative(row, "season")
		if err != nil {
			return nil, err
		}
		if year < first || year > last {
			continue
		}
		id := row["game_id"]
		for _, score := range [...]string{"home_score", "away_score"} {
			if _, err := nonnegative(row, score); err != nil {
				return nil, fmt.Errorf("game %q: %w", id, err)
			}
		}
		flag := row["div_game"]
		if missing(id) || ids[id] || flag != "0" && flag != "1" {
			return nil, fmt.Errorf("invalid rotation evidence for game %q", id)
		}
		ids[id] = true
		home, err := ResolveTeam(year, row["home_team"])
		if err != nil {
			return nil, err
		}
		away, err := ResolveTeam(year, row["away_team"])
		if err != nil {
			return nil, err
		}
		if home.Franchise == away.Franchise {
			return nil, fmt.Errorf("game %q has identical teams", id)
		}
		if byYear[year] == nil {
			byYear[year] = map[string]*rotationEvidence{}
		}
		for _, pair := range [][2]string{{home.Franchise, away.Franchise}, {away.Franchise, home.Franchise}} {
			ev := byYear[year][pair[0]]
			if ev == nil {
				ev = &rotationEvidence{map[string]int{}, map[string]int{}}
				byYear[year][pair[0]] = ev
			}
			ev.opponents[pair[1]]++
			if flag == "1" {
				ev.rivals[pair[1]]++
			}
		}
	}
	out := map[int]map[string]Rotation{}
	for year := first; year <= last; year++ {
		data, err := seasonRotations(year, byYear[year])
		if err != nil {
			return nil, err
		}
		out[year] = data
	}
	return out, nil
}

func inAFC(team string) bool {
	switch team {
	case "BAL", "BUF", "CIN", "CLE", "DEN", "HOU", "IND", "JAX", "KC", "LAC", "LV", "MIA", "NE", "NYJ", "PIT", "TEN":
		return true
	}
	return false
}

func seasonRotations(year int, input map[string]*rotationEvidence) (map[string]Rotation, error) {
	if len(input) != 32 {
		return nil, fmt.Errorf("%d: rotation requires 32 franchises, got %d", year, len(input))
	}
	keys := slices.Sorted(maps.Keys(input))
	own := map[string][4]string{}
	groups := map[[4]string]bool{}
	for _, team := range keys {
		ev := input[team]
		if len(ev.rivals) != 3 {
			return nil, fmt.Errorf("%d %s: expected three rivals", year, team)
		}
		group := []string{team}
		for r, n := range ev.rivals {
			if n != 2 || ev.opponents[r] != 2 || inAFC(team) != inAFC(r) {
				return nil, fmt.Errorf("%d %s: invalid rivalry with %s", year, team, r)
			}
			group = append(group, r)
		}
		slices.Sort(group)
		own[team] = [4]string(group)
		groups[own[team]] = true
	}
	if len(groups) != 8 {
		return nil, fmt.Errorf("%d: invalid division partition", year)
	}
	out := make(map[string]Rotation, len(input))
	for _, team := range keys {
		group := own[team]
		for _, peer := range group {
			if own[peer] != group {
				return nil, fmt.Errorf("%d %s: nonreciprocal division", year, team)
			}
		}
		r := Rotation{Division: group}
		same, other := 0, 0
		for opp := range groups {
			if opp == group {
				continue
			}
			full := true
			for _, club := range opp {
				if input[team].opponents[club] != 1 {
					full = false
					break
				}
			}
			if !full {
				continue
			}
			if inAFC(team) == inAFC(opp[0]) {
				r.SameConference = opp
				same++
			} else {
				r.OtherConference = opp
				other++
			}
		}
		canceledPair := year == 2022 && (team == "BUF" || team == "CIN")
		if other != 1 || (same != 1 && !(same == 0 && canceledPair)) {
			return nil, fmt.Errorf("%d %s: ambiguous or incomplete rotation (%d same, %d other)", year, team, same, other)
		}
		out[team] = r
	}
	for _, team := range keys {
		r := out[team]
		if r.SameConference != ([4]string{}) {
			continue
		}
		for _, peer := range r.Division {
			if peer == team {
				continue
			}
			d := out[peer].SameConference
			if d == ([4]string{}) || r.SameConference != ([4]string{}) && r.SameConference != d {
				return nil, fmt.Errorf("%d %s: no consensus on missing rotation", year, team)
			}
			r.SameConference = d
		}
		missingClub := "BUF"
		if team == "BUF" {
			missingClub = "CIN"
		}
		if !slices.Contains(r.SameConference[:], missingClub) || input[team].opponents[missingClub] != 0 {
			return nil, fmt.Errorf("%d %s: expected only canceled BUF–CIN matchup", year, team)
		}
		for _, club := range r.SameConference {
			if club != missingClub && input[team].opponents[club] != 1 {
				return nil, fmt.Errorf("%d %s: additional rotation gap", year, team)
			}
		}
		r.InferredSameConference = true
		out[team] = r
	}
	for _, team := range keys {
		r := out[team]
		for _, opp := range r.SameConference {
			if out[opp].SameConference != r.Division {
				return nil, fmt.Errorf("%d %s: nonreciprocal same-conference rotation", year, team)
			}
		}
		for _, opp := range r.OtherConference {
			if out[opp].OtherConference != r.Division {
				return nil, fmt.Errorf("%d %s: nonreciprocal opposite-conference rotation", year, team)
			}
		}
	}
	return out, nil
}
