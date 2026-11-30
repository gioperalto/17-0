package main

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestQuickPlayPostgresLeaderboardOrdering(t *testing.T) {
	a, mux, _ := quickPlaySetup(t)
	const path = leaderboardURL + "?mode=quickplay"
	if board := h2hRequest[testLeaderboard](t, mux, "GET", path, nil, nil, 200); board.Entries == nil || len(board.Entries) != 0 || board.HasNext {
		t.Fatalf("empty board: %+v", board)
	}
	if _, err := a.db.Exec(`INSERT INTO players(id,handle,recovery_hash,score,pro_score)
 SELECT h,h,sha256(convert_to(h,'UTF8')),2400,2400 FROM unnest(ARRAY['seed-a','seed-b','seed-c','seed-d','seed-idle']) h;
 INSERT INTO quickplay_standings VALUES ('seed-b',2,1),('seed-a',2,1),('seed-c',2,0),('seed-d',0,1)`); err != nil {
		t.Fatal(err)
	}
	board := h2hRequest[struct{ Entries []map[string]json.RawMessage }](t, mux, "GET", path, nil, nil, 200)
	var got []string
	for _, row := range board.Entries {
		if len(row) != 4 || row["rank"] == nil || row["wins"] == nil || row["losses"] == nil {
			t.Fatalf("unexpected Quick Play entry: %v", row)
		}
		var handle string
		if err := json.Unmarshal(row["handle"], &handle); err != nil {
			t.Fatal(err)
		}
		got = append(got, handle)
	}
	if want := []string{"seed-c", "seed-a", "seed-b", "seed-d"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}
	for i, handle := range got {
		profile := h2hRequest[struct{ QuickPlay map[string]json.RawMessage }](t, mux, "GET", "/api/h2h/profiles/"+handle, nil, nil, 200)
		for _, k := range []string{"rank", "wins", "losses"} {
			if !reflect.DeepEqual(profile.QuickPlay[k], board.Entries[i][k]) {
				t.Fatalf("%s %s disagrees with board: %v", handle, k, profile.QuickPlay)
			}
		}
	}
}

func TestQuickPlayPostgresUpgradeDoesNotBackfillOrRecountReceipt(t *testing.T) {
	a, left, _ := quickPlaySetup(t)
	player, cookie := h2hAccount(t, left)
	done, cmd := finishQuickPlay(t, left, cookie, h2hRequest[quickPlayResponse](t, left, "GET", quickPlayMatch, nil, cookie, 200))
	// Restore the old schema after saving a real receipt. The draft/write JSON
	// format is unchanged, so this stands in for a receipt from the old binary.
	if _, err := a.db.Exec(`DROP TABLE quickplay_standings;
 DELETE FROM player_trophies WHERE achievement_id='quickplay-first';
 UPDATE players SET score=1700,wins=18,losses=2,pro_score=1300,pro_wins=3,pro_losses=1`); err != nil {
		t.Fatal(err)
	}
	_, _, api := h2hTestSetup(t, os.Getenv("DATABASE_URL"))
	upgraded, closeUpgraded := (&application{catalog: api.catalog}).onlineHandler(t.Context())
	t.Cleanup(closeUpgraded)
	replay := h2hRequest[quickPlayResponse](t, upgraded, "POST", quickPlayMatch+"/pick", cmd, cookie, 200)
	if !reflect.DeepEqual(replay, done) {
		t.Fatal("existing receipt changed after migration")
	}
	var rows, recent int
	var legacy, pro [3]int
	if err := a.db.QueryRow(`SELECT (SELECT count(*) FROM quickplay_standings), (SELECT count(*) FROM recent_rosters),
 score,wins,losses,pro_score,pro_wins,pro_losses FROM players WHERE handle=$1`, player.Handle).Scan(&rows, &recent, &legacy[0], &legacy[1], &legacy[2], &pro[0], &pro[1], &pro[2]); err != nil {
		t.Fatal(err)
	}
	if rows != 0 || recent != 1 || legacy != [3]int{1700, 18, 2} || pro != [3]int{1300, 3, 1} {
		t.Fatalf("upgrade changed existing data: standings=%d recent=%d legacy=%v pro=%v", rows, recent, legacy, pro)
	}
	rankedTestTrophies(t, upgraded, cookie)
	next := h2hRequest[quickPlayResponse](t, upgraded, "GET", quickPlayMatch, nil, cookie, 200)
	finishQuickPlay(t, upgraded, cookie, next)
	profile := h2hRequest[struct {
		Achievements []string
		Badges       []publicBadge
	}](t, upgraded, "GET", "/api/h2h/profiles/"+player.Handle, nil, nil, 200)
	if !reflect.DeepEqual(profile.Achievements, []string{"quickplay-first"}) || !reflect.DeepEqual(profile.Badges, []publicBadge{{"quickplay-first", "Quick Play Royalty", "server"}}) {
		t.Fatalf("Quick Play award missing from public profile: %+v", profile)
	}
	board := h2hRequest[testLeaderboard](t, upgraded, "GET", leaderboardURL+"?mode=quickplay", nil, nil, 200)
	if len(board.Entries) != 1 || board.Entries[0].Wins+board.Entries[0].Losses != 1 {
		t.Fatalf("new game not counted exactly once: %+v", board)
	}
}
