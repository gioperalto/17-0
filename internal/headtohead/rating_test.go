package headtohead

import (
	"testing"
	"time"
)

func TestLeagueNames(t *testing.T) {
	for score, want := range map[int]string{0: "Garbage Time", 1000: "Rookie League", 1200: "Pro League", 1600: "Contender League", 2000: "Elite League"} {
		if got := LeagueName(score); got != want {
			t.Errorf("LeagueName(%d) = %q, want %q", score, got, want)
		}
	}
}

func TestTierBoundaries(t *testing.T) {
	for _, c := range []struct{ score, tier int }{{0, 1}, {999, 1}, {1000, 2}, {1199, 2}, {1200, 3}, {1599, 3}, {1600, 4}, {1999, 4}, {2000, 5}, {2400, 5}} {
		if got := League(c.score); got != c.tier {
			t.Errorf("score %d: got tier %d want %d", c.score, got, c.tier)
		}
	}
}

func TestRatingRewardsUpsetsAndPromotesAtTheBoundary(t *testing.T) {
	up, stronger := Settle(1199, 1400)
	even, _ := Settle(1199, 1199)
	cheap, weaker := Settle(1199, 799)
	_, lossToStronger := Settle(1400, 1199)
	_, lossToWeaker := Settle(799, 1199)
	if !(up > even && even > cheap && League(up) == 3 && stronger < 1400 && weaker < 799 && lossToStronger > lossToWeaker) {
		t.Fatalf("unexpected settlements: up=%d even=%d cheap=%d losses=%d/%d", up, even, cheap, lossToStronger, lossToWeaker)
	}
	if win, loss := Settle(2400, 0); win != 2400 || loss != 0 {
		t.Fatalf("bounds: %d,%d", win, loss)
	}
}

func TestOpponentPrefersNearestLeagueThenFIFO(t *testing.T) {
	now := time.Unix(100, 0)
	player := QueueEntry{PlayerID: "me", Score: 1520, Joined: now}
	entries := []QueueEntry{
		{PlayerID: "me", Score: 1520, Joined: now.Add(-10 * time.Second)},
		{PlayerID: "far", Score: 900, Joined: now.Add(-9 * time.Second)},
		{PlayerID: "adjacent", Score: 1000, Joined: now.Add(-8 * time.Second)},
		{PlayerID: "same-new", Score: 1599, Joined: now},
		{PlayerID: "same-old", Score: 1500, Joined: now.Add(-1 * time.Second)},
	}
	for n, want := range map[int]string{5: "same-old", 4: "same-new", 3: "adjacent", 2: "far"} {
		got, ok := FindOpponent(player, entries[:n])
		if !ok || got.PlayerID != want {
			t.Errorf("%d entries: got %v, want %s", n, got, want)
		}
	}
	if _, ok := FindOpponent(player, entries[:1]); ok {
		t.Error("must not match a player with themselves")
	}
}
