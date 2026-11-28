package main

import (
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
)

func TestSeasonReportEvidence(t *testing.T) {
	e := &catalog.InjuryEvidence{StatRows: 16, Reports: 11, Conflicts: 2, Statuses: map[string]int{
		"Out": 2, "Doubtful": 1, "Questionable": 3, "Probable": 1, "Note": 1,
	}}
	severe, known := seasonReportEvidence(e)
	if severe != 3 || known != 7 {
		t.Fatalf("got %d severe of %d known reports", severe, known)
	}
	for _, input := range []*catalog.InjuryEvidence{nil, {}, {Reports: 3, Conflicts: 2}} {
		if severe, known := seasonReportEvidence(input); severe != 0 || known != 0 {
			t.Fatalf("unevidenced report counts: %d/%d", severe, known)
		}
	}
}

func TestSeasonOpponentMargin(t *testing.T) {
	got, err := seasonOpponentMargin(catalog.OpponentContext{Opponent: "CIN", PointDifferential: 96, CompletedGames: 16})
	if err != nil || got != 6 {
		t.Fatalf("got %v, %v; want 6", got, err)
	}
	if _, err := seasonOpponentMargin(catalog.OpponentContext{}); err == nil {
		t.Fatal("treated missing evidence as a league-average opponent")
	}
}
