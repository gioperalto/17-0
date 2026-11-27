package nfldata

import (
	"fmt"
	"io"
)

// DivisionStanding is the published regular-season placement, not a rank
// recomputed from wins or points.
type DivisionStanding struct {
	Division string
	Rank     int
}

// ReadDivisionStandings indexes complete post-realignment division ranks by
// season and canonical franchise. Every division must contain ranks 1–4.
func ReadDivisionStandings(r io.Reader, first, last int) (map[int]map[string]DivisionStanding, error) {
	if first < 2002 || last < first || last > 9999 {
		return nil, fmt.Errorf("invalid standings season range")
	}
	rows, err := readTable(r, "season team conf division div_rank")
	if err != nil {
		return nil, err
	}
	byYear := map[int]map[string]DivisionStanding{}
	ranks := map[int]map[string]uint8{}
	for _, row := range rows {
		y, err := nonnegative(row, "season")
		if err != nil {
			return nil, err
		}
		if y < first || y > last {
			continue
		}
		id, err := ResolveTeam(y, row["team"])
		if err != nil {
			return nil, err
		}
		team := id.Franchise
		rank, err := nonnegative(row, "div_rank")
		if err != nil || rank < 1 || rank > 4 {
			return nil, fmt.Errorf("%d %s: invalid div_rank %q", y, team, row["div_rank"])
		}
		conf := "NFC"
		if inAFC(team) {
			conf = "AFC"
		}
		div := row["division"]
		if row["conf"] != conf || (div != conf+" East" && div != conf+" North" && div != conf+" South" && div != conf+" West") {
			return nil, fmt.Errorf("%d %s: invalid conference or division", y, team)
		}
		if byYear[y] == nil {
			byYear[y] = map[string]DivisionStanding{}
			ranks[y] = map[string]uint8{}
		}
		if _, exists := byYear[y][team]; exists {
			return nil, fmt.Errorf("%d %s: duplicate standing", y, team)
		}
		bit := uint8(1 << (rank - 1))
		if ranks[y][div]&bit != 0 {
			return nil, fmt.Errorf("%d %s: duplicate div_rank %d", y, div, rank)
		}
		ranks[y][div] |= bit
		byYear[y][team] = DivisionStanding{Division: div, Rank: rank}
	}
	for y := first; y <= last; y++ {
		if len(byYear[y]) != 32 || len(ranks[y]) != 8 {
			return nil, fmt.Errorf("%d: incomplete division standings", y)
		}
	}
	return byYear, nil
}
