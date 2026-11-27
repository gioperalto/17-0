package simulation

import (
	"math"
	"testing"
)

func TestReplayKeepsTimelineAndUsesSameDrawForInjury(t *testing.T) {
	var games [Games]GameInput
	for i := range games {
		games[i] = GameInput{WinChance: .8, Draw: .4}
	}
	games[7] = GameInput{WinChance: .35, Draw: .4, Recovery: []Recovery{{PlayerID: "qb", WinChance: .6}, {PlayerID: "te", WinChance: .38}}}
	result, err := Replay(games)
	if err != nil {
		t.Fatal(err)
	}
	lost := result.Games[7]
	if result.Wins != 16 || result.Losses != 1 || result.FirstLoss != 8 || lost.EnteringWins != 7 || lost.Won || len(lost.CostWin) != 1 || lost.CostWin[0] != "qb" {
		t.Fatalf("unexpected result: %+v, game %+v", result, lost)
	}
	if next := result.Games[8]; next.EnteringWins != 7 || next.EnteringLosses != 1 || !next.Won {
		t.Fatalf("wrong next game: %+v", next)
	}
}

func TestReplayRejectsInvalidEvidenceAndHandlesProbabilityEdges(t *testing.T) {
	var games [Games]GameInput
	games[0].WinChance = 1
	result, err := Replay(games)
	if err != nil || result.Wins != 1 || result.FirstLoss != 2 {
		t.Fatalf("bounds: %+v, %v", result, err)
	}
	for _, bad := range []GameInput{
		{WinChance: math.NaN()}, {Draw: 1}, {Draw: math.Inf(-1)},
		{Recovery: []Recovery{{PlayerID: "qb", WinChance: .1}, {PlayerID: "qb", WinChance: .2}}},
		{WinChance: .5, Recovery: []Recovery{{PlayerID: "qb", WinChance: .4}}},
	} {
		games[3] = bad
		if _, err := Replay(games); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}
