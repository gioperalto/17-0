package main

import (
	"context"
	"database/sql"
	"encoding/json"

	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

const challengesPath = "/api/h2h/challenges"

func socialInvite(t *testing.T, mux http.Handler, from *http.Cookie, to string) socialChallenge {
	t.Helper()
	w := accountRequest(mux, "POST", challengesPath, map[string]string{"handle": to}, from)
	var c socialChallenge
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &c) != nil || c.ID == "" || c.Ranked || c.Recipient != to || c.Status != "pending" || c.MatchID != "" || c.ExpiresAt.Sub(c.CreatedAt) != 10*time.Minute {
		t.Fatalf("invalid invite response: %d %s", w.Code, w.Body)
	}
	return c
}

func TestPostgresSocialChallengeAccess(t *testing.T) {
	_, mux := socialTestOpen(t, nil)
	a, alice := socialTestPlayer(t, mux)
	b, bob := socialTestPlayer(t, mux)
	_, eve := socialTestPlayer(t, mux)
	c := socialInvite(t, mux, alice, b)
	if c.Sender != a {
		t.Fatalf("unexpected sender: %q", c.Sender)
	}
	if w := accountRequest(mux, "GET", challengesPath, nil, eve); w.Code != 200 || w.Body.String() != "{\"challenges\":[]}\n" {
		t.Fatalf("challenge leaked to unrelated player: %d %s", w.Code, w.Body)
	}
	if w := accountRequest(mux, "GET", challengesPath, nil, bob); w.Code != 200 || !strings.Contains(w.Body.String(), c.ID) {
		t.Fatalf("missing incoming challenge: %d %s", w.Code, w.Body)
	}
	for _, check := range []struct {
		path   string
		cookie *http.Cookie
		status int
	}{
		{"/accept", nil, 401}, {"/accept", eve, 404}, {"/accept", alice, 404},
		{"/cancel", bob, 404}, {"/decline", alice, 404}, {"/decline", bob, 200}, {"/accept", bob, 409},
	} {
		if w := accountRequest(mux, "POST", challengesPath+"/"+c.ID+check.path, nil, check.cookie); w.Code != check.status {
			t.Fatalf("%s: got %d %s, want %d", check.path, w.Code, w.Body, check.status)
		}
	}
	c = socialInvite(t, mux, alice, b)
	if w := accountRequest(mux, "POST", challengesPath+"/"+c.ID+"/cancel", nil, alice); w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"cancelled"`) {
		t.Fatalf("cancel: %d %s", w.Code, w.Body)
	}
}

func TestPostgresSocialChallengeExpiryAndRateLimit(t *testing.T) {
	a, mux := socialTestOpen(t, nil)
	h, from := socialTestPlayer(t, mux)
	b, bob := socialTestPlayer(t, mux)
	for handle, status := range map[string]int{h: 400, "missing": 404} {
		if w := accountRequest(mux, "POST", challengesPath, map[string]string{"handle": handle}, from); w.Code != status {
			t.Fatalf("invalid target %q: %d %s", handle, w.Code, w.Body)
		}
	}
	if w := accountRequest(mux, "POST", challengesPath, map[string]any{"handle": b, "ranked": true}, from); w.Code != 400 {
		t.Fatalf("client-controlled ranked flag: %d %s", w.Code, w.Body)
	}
	c := socialInvite(t, mux, from, b)
	if w := accountRequest(mux, "POST", challengesPath, map[string]string{"handle": b}, from); w.Code != 409 {
		t.Fatalf("duplicate invite: %d %s", w.Code, w.Body)
	}
	if _, err := a.db.Exec(`UPDATE player_challenges SET created_at=now()-interval '10 minutes', expires_at=now() WHERE id=$1`, c.ID); err != nil {
		t.Fatal(err)
	}
	if w := accountRequest(mux, "GET", challengesPath, nil, bob); w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"expired"`) {
		t.Fatalf("expired list: %d %s", w.Code, w.Body)
	}
	if w := accountRequest(mux, "POST", challengesPath+"/"+c.ID+"/accept", nil, bob); w.Code != 409 {
		t.Fatalf("accepted expired invite: %d %s", w.Code, w.Body)
	}
	socialInvite(t, mux, from, b)
	for i := 0; i < 4; i++ {
		handle, _ := socialTestPlayer(t, mux)
		socialInvite(t, mux, from, handle)
	}
	handle, _ := socialTestPlayer(t, mux)
	if w := accountRequest(mux, "POST", challengesPath, map[string]string{"handle": handle}, from); w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatalf("rate limit: %d %s", w.Code, w.Body)
	}
}

func TestPostgresSocialChallengeAcceptCommitsExactlyOnce(t *testing.T) {
	fail := true
	callback := func(ctx context.Context, tx *sql.Tx, sender, recipient string) (string, error) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO test_unranked_matches VALUES ('match-1', $1, $2, false)`, sender, recipient); err != nil {
			return "", err
		}
		if fail {
			return "", errSocialMatchUnavailable
		}
		return "match-1", nil
	}
	a, mux := socialTestOpen(t, callback)
	if _, err := a.db.Exec(`CREATE TABLE test_unranked_matches (id text PRIMARY KEY, sender text NOT NULL, recipient text NOT NULL, ranked boolean NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	h, alice := socialTestPlayer(t, mux)
	b, bob := socialTestPlayer(t, mux)
	c := socialInvite(t, mux, alice, b)
	path := challengesPath + "/" + c.ID + "/accept"
	if w := accountRequest(mux, "POST", path, nil, bob); w.Code != 409 {
		t.Fatalf("failed match should be retryable: %d %s", w.Code, w.Body)
	}
	var matches int
	if err := a.db.QueryRow(`SELECT count(*) FROM test_unranked_matches`).Scan(&matches); err != nil || matches != 0 {
		t.Fatalf("failed transaction left %d match(es): %v", matches, err)
	}
	fail = false
	var concurrent sync.WaitGroup
	for i := 0; i < 2; i++ {
		concurrent.Go(func() {
			w := accountRequest(mux, "POST", path, nil, bob)
			var accepted socialChallenge
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &accepted) != nil || accepted.Status != "accepted" || accepted.MatchID != "match-1" || accepted.Ranked {
				t.Errorf("accept: %d %s", w.Code, w.Body)
			}
		})
	}
	concurrent.Wait()
	var from, to string
	var ranked bool
	err := a.db.QueryRow(`SELECT s.handle, r.handle, m.ranked FROM test_unranked_matches m
		JOIN players s ON s.id=m.sender JOIN players r ON r.id=m.recipient WHERE m.id='match-1'`).Scan(&from, &to, &ranked)
	if err != nil || from != h || to != b || ranked {
		t.Fatalf("unranked result: %q %q %v %v", from, to, ranked, err)
	}
	if err := a.db.QueryRow(`SELECT count(*) FROM players WHERE score<>1000 OR wins<>0 OR losses<>0`).Scan(&matches); err != nil || matches != 0 {
		t.Fatalf("accept mutated %d player standings: %v", matches, err)
	}
}
