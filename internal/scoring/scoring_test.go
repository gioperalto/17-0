package scoring

import (
	"slices"
	"testing"

	"github.com/gioperalto/17-0/internal/nfldata"
)

func TestOffenseHalfPPR(t *testing.T) {
	g := nfldata.OffenseLine{PassingYards: 251, PassingTDs: 2, PassingInterceptions: 1, PassingTwoPoint: 1, RushingYards: -3, ReceivingYards: 21, Receptions: 2, ReceivingTDs: 1, RushingFumblesLost: 1}
	if got := Offense(g); got != 2484 {
		t.Fatalf("got %d, want 2484 hundredths", got)
	}
}

func TestKickerDistanceBoundariesAndIncomplete(t *testing.T) {
	g := nfldata.KickerLine{FieldGoals: nfldata.Kicks{Attempts: 7, Made: 5, Blocked: 1, Missed: 1}, ExtraPoints: nfldata.Kicks{Attempts: 3, Made: 2, Blocked: 1}, MadeDistances: nfldata.Distances{Complete: true, Yards: []int{39, 40, 49, 50, 62}}}
	if got, ok := Kicker(g); !ok || got != 2000 {
		t.Fatalf("got %d, %v; want 2000, true", got, ok)
	}
	g.MadeDistances.Complete = false
	if _, ok := Kicker(g); ok {
		t.Fatal("scored an incomplete distance list")
	}
	g.MadeDistances.Complete = true
	g.MadeDistances.Yards = nil
	if _, ok := Kicker(g); ok {
		t.Fatal("scored a mismatched distance list")
	}
}

func TestDefenseScoreboardTiers(t *testing.T) {
	g := nfldata.DefenseLine{Box: &nfldata.DefenseBox{Sacks: 3, Interceptions: 2, OpponentFumbleRecoveries: 1, Safeties: 1}, Touchdowns: &nfldata.DefenseTouchdowns{Defense: 1, PuntReturn: 1, KickoffReturn: 1, OtherKickPlay: 1}}
	for against, want := range map[int]Points{0: 4500, 1: 4200, 6: 4200, 7: 3900, 13: 3900, 14: 3600, 20: 3600, 21: 3500, 27: 3500, 28: 3400, 34: 3400, 35: 3100} {
		g.PointsAgainst = against
		if got, ok := Defense(g); !ok || got != want {
			t.Errorf("against %d: got %d, %v; want %d", against, got, ok, want)
		}
	}
	g.Box = nil
	if _, ok := Defense(g); ok {
		t.Error("scored missing box")
	}
	g.Box, g.Touchdowns = &nfldata.DefenseBox{}, nil
	if _, ok := Defense(g); ok {
		t.Error("scored unverified touchdowns")
	}
}

func TestSummarizeDoesNotMutateAndCountsKnownZero(t *testing.T) {
	input := []Points{1000, 0, -200, 600}
	s, ok := Summarize(input)
	if !ok || s.Games != 4 || s.Average != 3.5 || s.Floor != -0.5 || s.Ceiling != 7 {
		t.Fatalf("got %+v, %v", s, ok)
	}
	if !slices.Equal(input, []Points{1000, 0, -200, 600}) {
		t.Fatal("summary modified input")
	}
	if _, ok := Summarize(nil); ok {
		t.Fatal("empty evidence scored")
	}
	s, ok = Summarize([]Points{125})
	if !ok || s.Games != 1 || s.Average != 1.25 || s.Floor != 1.25 || s.Ceiling != 1.25 {
		t.Fatalf("single game: %+v, %v", s, ok)
	}
}
