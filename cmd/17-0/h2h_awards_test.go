package main

import (
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gioperalto/17-0/internal/accounts"
	"github.com/gioperalto/17-0/internal/headtohead"
)

const trophyPath = "/api/identity/trophies"

func rankedTestTrophies(t *testing.T, mux http.Handler, cookie *http.Cookie, want ...string) []accounts.Trophy {
	t.Helper()
	trophies := h2hRequest[[]accounts.Trophy](t, mux, "GET", trophyPath, nil, cookie, 200)
	ids := make([]string, 0, len(trophies))
	for _, trophy := range trophies {
		if trophy.Source != "server" || trophy.UnlockedAt.IsZero() {
			t.Fatalf("not a permanent server trophy: %+v", trophy)
		}
		ids = append(ids, trophy.ID)
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("trophies: got %v, want %v", ids, want)
	}
	return trophies
}

func rankedTestMatch(t *testing.T, a *accountHTTP, mux http.Handler, one, two *http.Cookie) string {
	t.Helper()
	return rankedTestMatchMode(t, a, mux, one, two, "pro")
}

func rankedTestMatchMode(t *testing.T, a *accountHTTP, mux http.Handler, one, two *http.Cookie, mode string) string {
	t.Helper()
	queue := h2hQueuePath + "?mode=" + mode
	h2hRequest[headtohead.QueueStatus](t, mux, "POST", queue, nil, one, 200)
	q := h2hRequest[headtohead.QueueStatus](t, mux, "POST", queue, nil, two, 200)
	if q.Status != "matched" || q.MatchID == "" {
		t.Fatalf("matchmaking: %+v", q)
	}
	if _, err := a.db.Exec(`UPDATE h2h_matches SET deadline=clock_timestamp()-interval '1 second' WHERE id=$1`, q.MatchID); err != nil {
		t.Fatal(err)
	}
	return "/api/h2h/matches/" + q.MatchID
}

func TestH2HPostgresLegacySettlementDoesNotAwardTrophies(t *testing.T) {
	a, mux, _ := h2hTestSetup(t, accountTestDSN(t))
	player, one := h2hAccount(t, mux)
	if _, err := a.db.Exec(`INSERT INTO player_trophies(player_id,achievement_id,verified_at)
		SELECT id,'h2h-first','2025-01-02 00:00:00+00' FROM players WHERE handle=$1`, player.Handle); err != nil {
		t.Fatal(err)
	}
	before := rankedTestTrophies(t, mux, one, "h2h-first")
	_, two := h2hAccount(t, mux)
	path := rankedTestMatchMode(t, a, mux, one, two, "standard")
	v := h2hRequest[h2hMatchView](t, mux, "GET", path, nil, one, 200)
	if v.Result == nil || v.Result.ScoreAfter == nil {
		t.Fatal("legacy match did not settle")
	}
	after := rankedTestTrophies(t, mux, one, "h2h-first")
	if !slices.Equal(before, after) {
		t.Fatal("legacy award was rewritten")
	}
	rankedTestTrophies(t, mux, two)
}

func TestH2HPostgresRankedAwardsPersistOnce(t *testing.T) {
	dsn := accountTestDSN(t)
	a, mux, _ := h2hTestSetup(t, dsn)
	alice, one := h2hAccount(t, mux)
	_, two := h2hAccount(t, mux)
	_, fresh := h2hAccount(t, mux)
	rankedTestTrophies(t, mux, one)
	path := rankedTestMatch(t, a, mux, one, two)
	v := h2hRequest[h2hMatchView](t, mux, "GET", path, nil, one, 200)
	winner, loser := one, two
	if v.Result.Winner != alice.Handle {
		winner, loser = two, one
	}
	before := rankedTestTrophies(t, mux, winner, "h2h-first", "h2h-top-ten")
	rankedTestTrophies(t, mux, loser, "h2h-top-ten")
	rankedTestTrophies(t, mux, fresh)
	registerSocial(mux, a, nil)
	profile := h2hRequest[struct {
		Achievements []string `json:"achievements"`
	}](t, mux, "GET", "/api/h2h/profiles/"+v.Result.Winner, nil, nil, 200)
	if !slices.Equal(profile.Achievements, []string{"h2h-first", "h2h-top-ten"}) {
		t.Fatalf("public profile omitted verified awards: %+v", profile)
	}
	a.close()
	_, mux, _ = h2hTestSetup(t, dsn)
	h2hRequest[h2hMatchView](t, mux, "GET", path, nil, two, 200)
	after := rankedTestTrophies(t, mux, winner, "h2h-first", "h2h-top-ten")
	if !slices.Equal(before, after) {
		t.Fatalf("replay rewrote trophies: %v vs %v", before, after)
	}
}

func TestH2HRankedCatalog(t *testing.T) {
	mux := http.NewServeMux()
	registerAchievements(mux, "", shareKey{})
	awards := h2hRequest[[]achievement](t, mux, "GET", "/api/achievements", nil, nil, 200)
	want := map[string]string{
		"h2h-pro": "Called Up", "h2h-elite": "Gold Jacket", "h2h-ten": "Ten Straight", "h2h-five": "Rebuild Year",
		"h2h-upset": "Any Given Sunday", "h2h-giant": "Giant Slayer", "h2h-first": "King of the Hill", "h2h-top-ten": "Playoff Picture",
	}
	for _, award := range awards {
		if strings.HasPrefix(award.ID, "h2h-") {
			if want[award.ID] != award.Name || award.Criteria == "" || award.Mark == "" || award.URL != "" {
				t.Fatalf("unexpected ranked definition: %+v", award)
			}
			delete(want, award.ID)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing definitions: %v", want)
	}
}

func TestH2HPostgresRankedAwardsCannotBeImported(t *testing.T) {
	_, mux, _ := h2hTestSetup(t, accountTestDSN(t))
	_, cookie := h2hAccount(t, mux)
	earned := map[string]map[string]int64{}
	for _, id := range []string{"h2h-pro", "h2h-elite", "h2h-ten", "h2h-five", "h2h-upset", "h2h-giant", "h2h-first", "h2h-top-ten", "quickplay-first", "perfect"} {
		earned[id] = map[string]int64{"until": time.Now().Add(time.Hour).UnixMilli()}
	}
	trophies := h2hRequest[[]accounts.Trophy](t, mux, "POST", trophyPath+"/import", map[string]any{"version": 1, "earned": earned}, cookie, 200)
	if len(trophies) != 1 || trophies[0].ID != "perfect" || trophies[0].Source != "legacy" {
		t.Fatalf("imported unexpected trophies: %+v", trophies)
	}
}

func TestH2HPostgresRankedAwardsRollbackAndConcurrentRetry(t *testing.T) {
	a, mux, _ := h2hTestSetup(t, accountTestDSN(t))
	alice, one := h2hAccount(t, mux)
	_, two := h2hAccount(t, mux)
	path := rankedTestMatch(t, a, mux, one, two)
	// Membership closes after trophies are written. Fail here, rather than
	// before the award write, to prove that the whole settlement rolls back.
	if _, err := a.db.Exec(`CREATE FUNCTION test_award_failure() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (SELECT 1 FROM player_trophies) THEN
				RAISE EXCEPTION 'injected failure after trophy write';
			END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER test_award_failure BEFORE UPDATE OF active ON h2h_members FOR EACH ROW EXECUTE FUNCTION test_award_failure()`); err != nil {
		t.Fatal(err)
	}
	h2hRequest[any](t, mux, "GET", path, nil, one, 503)
	var events, changed, finished, trophies int
	if err := a.db.QueryRow(`SELECT (SELECT count(*) FROM h2h_rating_events),
		(SELECT count(*) FROM players WHERE pro_score<>1000 OR pro_wins<>0 OR pro_losses<>0),
		(SELECT count(*) FROM h2h_matches WHERE settled_at IS NOT NULL),
		(SELECT count(*) FROM player_trophies)`).Scan(&events, &changed, &finished, &trophies); err != nil {
		t.Fatal(err)
	}
	if events+changed+finished+trophies != 0 {
		t.Fatalf("partial settlement: events=%d changed=%d finished=%d trophies=%d", events, changed, finished, trophies)
	}
	if _, err := a.db.Exec(`DROP TRIGGER test_award_failure ON h2h_members`); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if w := accountRequest(mux, "GET", path, nil, two); w.Code != 200 {
				t.Errorf("settlement retry: %d %s", w.Code, w.Body)
			}
		})
	}
	wg.Wait()
	v := h2hRequest[h2hMatchView](t, mux, "GET", path, nil, one, 200)
	if v.Result.Winner != alice.Handle {
		one, two = two, one
	}
	rankedTestTrophies(t, mux, one, "h2h-first", "h2h-top-ten")
	rankedTestTrophies(t, mux, two, "h2h-top-ten")
}

func TestH2HPostgresRankedPlacementUsesWholeLadder(t *testing.T) {
	a, mux, _ := h2hTestSetup(t, accountTestDSN(t))
	_, one := h2hAccount(t, mux)
	_, two := h2hAccount(t, mux)
	// Both participants will stay below this group regardless of the winner.
	// The unplayed account is #1, but does not earn either trophy. A wins,
	// losses, then bytewise handle tie-break decides the last paid places.
	if _, err := a.db.Exec(`INSERT INTO players(id,handle,recovery_hash,pro_score,pro_wins,pro_losses)
		SELECT id, id, decode(md5(id)||md5(id), 'hex'), score, wins, losses FROM (
			SELECT 'seed-'||i AS id, 1200 AS score, 3 AS wins, 0 AS losses FROM generate_series(1,7) i
			UNION ALL VALUES ('fresh',1300,0,0), ('ties-A',1200,2,1), ('ties-a',1200,2,1),
			('ties-b',1200,2,1), ('ties-0',1200,2,2), ('ties-1',1200,1,0)
		) seed`); err != nil {
		t.Fatal(err)
	}
	path := rankedTestMatch(t, a, mux, one, two)
	h2hRequest[h2hMatchView](t, mux, "GET", path, nil, one, 200)
	var recipients string
	var otherAwards int
	if err := a.db.QueryRow(`SELECT COALESCE(string_agg(player_id, ',' ORDER BY player_id COLLATE "C") FILTER (WHERE achievement_id='h2h-top-ten'), ''),
		count(*) FILTER (WHERE achievement_id<>'h2h-top-ten') FROM player_trophies`).Scan(&recipients, &otherAwards); err != nil {
		t.Fatal(err)
	}
	want := "seed-1,seed-2,seed-3,seed-4,seed-5,seed-6,seed-7,ties-A,ties-a"
	if recipients != want || otherAwards != 0 {
		t.Fatalf("top ten recipients: %v, want %v; other awards: %d", recipients, want, otherAwards)
	}
}

func TestH2HPostgresRankedStreakOnlyCountsConsecutiveRankedGames(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		priorWin              bool
		length                int
		wantWinner, wantLoser []string
	}{
		{"wins", true, 9, []string{"h2h-first", "h2h-ten", "h2h-top-ten"}, []string{"h2h-top-ten"}},
		{"losses", false, 4, []string{"h2h-first", "h2h-top-ten"}, []string{"h2h-five", "h2h-top-ten"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, mux, _ := h2hTestSetup(t, accountTestDSN(t))
			alice, one := h2hAccount(t, mux)
			bob, two := h2hAccount(t, mux)
			// Seed the same streak for both sides, an older opposite result,
			// and a more recent unranked game. The current winner is not fixed.
			if _, err := a.db.Exec(`INSERT INTO h2h_matches(id,ranked,mode,deadline,settled_at,state)
				SELECT 'prior-'||i, i<= $1, CASE WHEN i<=$1 THEN 'pro' ELSE 'standard' END, now(), now()+(i-$1-2)*interval '1 day', '{}'::jsonb
				FROM generate_series(0,$1::int+1) i`, tc.length); err != nil {
				t.Fatal(err)
			}
			if _, err := a.db.Exec(`INSERT INTO h2h_members(match_id,player_id,seat,score_before,active)
				SELECT g.id,p.id,CASE WHEN p.handle=$1 THEN 0 ELSE 1 END,1000,false
				FROM h2h_matches g CROSS JOIN players p WHERE p.handle IN ($1,$2)`, alice.Handle, bob.Handle); err != nil {
				t.Fatal(err)
			}
			if _, err := a.db.Exec(`INSERT INTO h2h_rating_events(match_id,player_id,score_before,score_after,won)
				SELECT match_id,player_id,1000,1000,$1::bool<>(match_id='prior-0')
				FROM h2h_members JOIN h2h_matches ON id=match_id WHERE ranked`, tc.priorWin); err != nil {
				t.Fatal(err)
			}
			path := rankedTestMatch(t, a, mux, one, two)
			v := h2hRequest[h2hMatchView](t, mux, "GET", path, nil, one, 200)
			if v.Result.Winner != alice.Handle {
				one, two = two, one
			}
			rankedTestTrophies(t, mux, one, tc.wantWinner...)
			rankedTestTrophies(t, mux, two, tc.wantLoser...)
		})
	}
}
