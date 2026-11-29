package main

import (
	"fmt"
	"net/http"
	"reflect"
	"testing"
)

const leaderboardURL = "/api/h2h/leaderboard"

func TestH2HPostgresLeaderboardModes(t *testing.T) {
	a, mux, api := h2hTestSetup(t, accountTestDSN(t))
	registerSocial(mux, a, api.createUnrankedMatch)
	if _, err := a.db.Exec(`ALTER TABLE players ADD COLUMN IF NOT EXISTS pro_score integer NOT NULL DEFAULT 1000,
	 ADD COLUMN IF NOT EXISTS pro_wins integer NOT NULL DEFAULT 0,
	 ADD COLUMN IF NOT EXISTS pro_losses integer NOT NULL DEFAULT 0`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(`INSERT INTO players(id, handle, recovery_hash)
	 SELECT i::text, 'fixture-' || lpad(i::text,3,'0'), sha256(convert_to(i::text,'UTF8')) FROM generate_series(1,102) i;
	 UPDATE players SET score=2400,wins=50 WHERE id='100';
	 UPDATE players SET pro_score=2400,pro_wins=50,pro_losses=3 WHERE id IN ('100','101','102');
	 UPDATE players SET pro_losses=2 WHERE id='102';`); err != nil {
		t.Fatal(err)
	}
	read := func(q string) testLeaderboard {
		return h2hRequest[testLeaderboard](t, mux, "GET", leaderboardURL+q, nil, nil, 200)
	}
	standard, pro := read(""), read("?mode=pro")
	if !reflect.DeepEqual(standard, read("?mode=standard")) || standard.Entries[0].Handle != "fixture-100" || standard.Entries[1].Handle != "fixture-001" {
		t.Fatalf("Standard: %+v", standard)
	}
	if len(pro.Entries) != 20 || !pro.HasNext || pro.Entries[0].Handle != "fixture-102" || pro.Entries[1].Handle != "fixture-100" || pro.Entries[2].Handle != "fixture-101" || pro.Entries[3].Score != 1000 || pro.Entries[3].Wins != 0 {
		t.Fatalf("Pro: %+v", pro)
	}
	if end := read("?mode=pro&page=5"); end.HasNext || len(end.Entries) != 20 || end.Entries[19].Rank != 100 {
		t.Fatalf("Pro cap: %+v", end)
	}
	for _, q := range []string{"?mode=", "?mode=PRO", "?mode=casual", "?mode=standard&mode=pro"} {
		if got := h2hRequest[map[string]string](t, mux, "GET", leaderboardURL+q, nil, nil, 400); got["error"] != "invalid_mode" {
			t.Fatalf("%s: %v", q, got)
		}
	}
	profile := h2hRequest[struct {
		Rank, Score, Wins, Losses int
		Pro                       struct{ Rank, Score, Wins, Losses int }
	}](t, mux, "GET", "/api/h2h/profiles/fixture-102", nil, nil, 200)
	if profile.Rank != 102 || profile.Score != 1000 || profile.Wins != 0 || profile.Pro.Rank != 1 || profile.Pro.Score != 2400 || profile.Pro.Wins != 50 || profile.Pro.Losses != 2 {
		t.Fatalf("dual projection: %+v", profile)
	}
}

type testLeaderboard struct {
	Page    int  `json:"page"`
	HasNext bool `json:"has_next"`
	Entries []struct {
		Rank   int    `json:"rank"`
		Handle string `json:"handle"`
		Score  int    `json:"score"`
		Wins   int    `json:"wins"`
		Losses int    `json:"losses"`
	} `json:"entries"`
}

func TestH2HLeaderboardUnavailable(t *testing.T) {
	h2hRequest[any](t, (&application{}).handler(), http.MethodGet, leaderboardURL, nil, nil, 503)
}

func TestH2HPostgresLeaderboard(t *testing.T) {
	a, mux, api := h2hTestSetup(t, accountTestDSN(t))
	registerSocial(mux, a, api.createUnrankedMatch)
	read := func(suffix string) testLeaderboard {
		return h2hRequest[testLeaderboard](t, mux, "GET", leaderboardURL+suffix, nil, nil, 200)
	}
	if got := read(""); got.Page != 1 || got.Entries == nil || len(got.Entries) != 0 || got.HasNext {
		t.Fatalf("empty leaderboard: %+v", got)
	}
	for _, q := range []string{"?page=0", "?page=6", "?page=-1", "?page=abc", "?page=", "?page=1&page=2"} {
		got := h2hRequest[map[string]string](t, mux, "GET", leaderboardURL+q, nil, nil, 400)
		if got["error"] != "invalid_page" {
			t.Fatalf("%s: %v", q, got)
		}
	}
	// Default scores include 0–0 accounts; padded handles make their
	// expected order independent of the insertion order.
	if _, err := a.db.Exec(`INSERT INTO players (id,handle,recovery_hash)
   SELECT i::text, 'player-' || lpad(i::text,3,'0'), sha256(convert_to(i::text,'UTF8'))
   FROM generate_series(1, 102) i;
   UPDATE players SET score=2400, wins=10, losses=2 WHERE id IN ('71','72');
   UPDATE players SET score=2400, wins=10, losses=1 WHERE id='73';
   UPDATE players SET score=2400, wins=9, losses=0 WHERE id='74';
   UPDATE players SET score=2399, wins=200, losses=0 WHERE id='75';`); err != nil {
		t.Fatal(err)
	}
	var top []string
	for page := 1; page <= 5; page++ {
		data := read(fmt.Sprintf("?page=%d", page))
		if data.Page != page || len(data.Entries) != 20 || data.HasNext != (page < 5) {
			t.Fatalf("page %d: %+v", page, data)
		}
		for _, row := range data.Entries {
			if row.Rank != len(top)+1 {
				t.Fatalf("noncontiguous rank: %+v", row)
			}
			top = append(top, row.Handle)
		}
	}
	want := []string{"player-073", "player-071", "player-072", "player-074", "player-075"}
	for i := 1; i <= 100; i++ {
		if i < 71 || i > 75 {
			want = append(want, fmt.Sprintf("player-%03d", i))
		}
	}
	if !reflect.DeepEqual(top, want) {
		t.Fatalf("rank order: %v", top)
	}
	if row := read("").Entries[0]; row.Score != 2400 || row.Wins != 10 || row.Losses != 1 {
		t.Fatalf("standings: %+v", row)
	}
	raw := h2hRequest[struct {
		Entries []map[string]any `json:"entries"`
	}](t, mux, "GET", leaderboardURL, nil, nil, 200)
	for _, row := range raw.Entries {
		if len(row) != 5 {
			t.Fatalf("unexpected public fields: %v", row)
		}
	}
	for _, tc := range []struct {
		handle string
		rank   int
	}{{"player-073", 1}, {"player-001", 6}, {"player-102", 102}} {
		profile := h2hRequest[struct {
			Rank int `json:"rank"`
		}](t, mux, "GET", "/api/h2h/profiles/"+tc.handle, nil, nil, 200)
		if profile.Rank != tc.rank {
			t.Fatalf("%s: rank %d, want %d", tc.handle, profile.Rank, tc.rank)
		}
	}
	if _, err := a.db.Exec(`DELETE FROM players WHERE id::integer > 17`); err != nil {
		t.Fatal(err)
	}
	if got := read(""); len(got.Entries) != 17 || got.HasNext {
		t.Fatalf("short page: %+v", got)
	}
	if got := read("?page=2"); got.Entries == nil || len(got.Entries) != 0 || got.HasNext {
		t.Fatalf("past end: %+v", got)
	}
}
