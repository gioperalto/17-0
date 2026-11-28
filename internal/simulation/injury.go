package simulation

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
)

// AvailabilityPlayer describes a selected roster member. Role is the draft
// position, not a medical risk category. InjuryWeeks counts weeks with a
// qualifying injury signal among ReportedWeeks, not games missed. Use zero
// counts when historical report evidence is unavailable. ReportedWeeks must
// not include postseason weeks.
type AvailabilityPlayer struct {
	ID            string
	Role          string
	InjuryWeeks   int
	ReportedWeeks int
}

// InjuryOnset gives the simulator's per-available-game injury chance.
// The caller supplies validated evidence counts. Defense has no injury model.
func InjuryOnset(player AvailabilityPlayer) (float64, bool) {
	var onset float64
	switch player.Role {
	case "QB":
		onset = .010
	case "RB":
		onset = .018
	case "WR", "WR1", "WR2":
		onset = .014
	case "TE":
		onset = .015
	case "K":
		onset = .006
	default:
		return 0, false
	}
	// Provisional game-design values, not NFL estimates. Ignore sparse
	// reporting and shrink the positive signal with 16 prior weeks. A
	// missing signal never discounts the role baseline.
	if player.ReportedWeeks >= 4 {
		onset += .05 * float64(player.InjuryWeeks) / (16 + float64(player.ReportedWeeks))
	}
	return onset, true
}

// GenerateAbsences produces fictional intervals ordered by first missed game,
// then player ID. A healthy season returns no intervals. Draws are independent
// of roster order, other players' draws, and the schedule and outcome streams.
func GenerateAbsences(seed [32]byte, roster []AvailabilityPlayer) ([]Absence, error) {
	const onsetStream, durationStream = 0, 1
	seen := make(map[string]bool, len(roster))
	var absences []Absence
	for _, player := range roster {
		if strings.TrimSpace(player.ID) == "" || seen[player.ID] {
			return nil, fmt.Errorf("blank or duplicate availability player ID %q", player.ID)
		}
		seen[player.ID] = true
		if player.ReportedWeeks < 0 || player.ReportedWeeks > Games || player.InjuryWeeks < 0 || player.InjuryWeeks > player.ReportedWeeks {
			return nil, fmt.Errorf("invalid injury evidence counts for %q", player.ID)
		}
		if player.Role == "D/ST" {
			continue
		}
		onset, ok := InjuryOnset(player)
		if !ok {
			return nil, fmt.Errorf("invalid availability role %q for %q", player.Role, player.ID)
		}
		for game := 1; game <= Games; {
			if injuryDraw(seed, player.ID, game, onsetStream) >= onset {
				game++
				continue
			}
			// Sample duration separately: 68/22/8/2% for 1/2/3/4 games.
			draw := injuryDraw(seed, player.ID, game, durationStream)
			duration := 1
			switch {
			case draw >= .98:
				duration = 4
			case draw >= .90:
				duration = 3
			case draw >= .68:
				duration = 2
			}
			absences = append(absences, Absence{PlayerID: player.ID, FirstMissed: game, Duration: duration})
			game += duration // No new onset while this interval is active.
		}
	}
	slices.SortFunc(absences, func(a, b Absence) int {
		if order := cmp.Compare(a.FirstMissed, b.FirstMissed); order != 0 {
			return order
		}
		return cmp.Compare(a.PlayerID, b.PlayerID)
	})
	return absences, nil
}

func injuryDraw(seed [32]byte, id string, game int, stream byte) float64 {
	const domain = "17-0:season-injury:v1\x00"
	var prefix [len(domain) + 32 + 2]byte
	copy(prefix[:], domain)
	copy(prefix[len(domain):], seed[:])
	prefix[len(prefix)-2] = byte(game)
	prefix[len(prefix)-1] = stream
	h := sha256.New()
	h.Write(prefix[:])
	h.Write([]byte(id))
	var digest [sha256.Size]byte
	h.Sum(digest[:0])
	return float64(binary.BigEndian.Uint64(digest[:8])>>11) * 0x1p-53
}
