package main

import (
	"fmt"

	"github.com/gioperalto/17-0/internal/catalog"
)

// seasonReportEvidence summarizes severity among named availability statuses.
// Neither count is a missed-game total or a complete observation denominator.
func seasonReportEvidence(e *catalog.InjuryEvidence) (severe, known int) {
	if e == nil {
		return 0, 0
	}
	severe = e.Statuses["Doubtful"] + e.Statuses["Out"]
	return severe, severe + e.Statuses["Questionable"] + e.Statuses["Probable"]
}

func seasonOpponentMargin(opp catalog.OpponentContext) (float64, error) {
	if opp.CompletedGames <= 0 {
		return 0, fmt.Errorf("missing completed-game evidence for opponent %q", opp.Opponent)
	}
	return float64(opp.PointDifferential) / float64(opp.CompletedGames), nil
}
