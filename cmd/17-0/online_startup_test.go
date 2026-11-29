package main

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestOnlineStartupWithoutDatabasePreservesSolo(t *testing.T) {
	gameFixture(t)
	t.Setenv("ONLINE_PLAY_ENABLED", "true")
	t.Setenv("DATABASE_URL", "")
	app := loadApplication(nil)
	handler, closeOnline := app.onlineHandler(t.Context())
	defer closeOnline()
	if w := accountRequest(handler, http.MethodGet, "/api/identity/me", nil, nil); w.Code != 503 {
		t.Fatalf("unconfigured identity: %d", w.Code)
	}
	if w := accountRequest(handler, http.MethodPost, "/api/draft/start", map[string]string{"mode": "pro"}, nil); w.Code != 200 {
		t.Fatalf("solo start: %d", w.Code)
	}
}

func TestPostgresOnlineStartupRejectsUnversionedSocialSchema(t *testing.T) {
	dsn := accountTestDSN(t)
	a, _ := accountTestOpen(t, dsn)
	if _, err := a.db.Exec(`CREATE TABLE player_challenges (id text, sender_id text, recipient_id text, status text, created_at timestamptz, expires_at timestamptz, match_id text)`); err != nil {
		t.Fatal(err)
	}
	gameFixture(t)
	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("ONLINE_PLAY_ENABLED", "true")
	handler, closeOnline := loadApplication(nil).onlineHandler(t.Context())
	defer closeOnline()
	if w := accountRequest(handler, http.MethodGet, "/api/identity/me", nil, nil); w.Code != 503 {
		t.Fatalf("incompatible schema left online play available: %d", w.Code)
	}
	if w := accountRequest(handler, http.MethodPost, "/api/draft/start", map[string]string{"mode": "pro"}, nil); w.Code != 200 {
		t.Fatalf("solo start: %d", w.Code)
	}
	var rolledBack bool
	if err := a.db.QueryRow(`SELECT to_regclass('player_contacts') IS NULL AND to_regclass('player_social_schema_version') IS NULL`).Scan(&rolledBack); err != nil || !rolledBack {
		t.Fatalf("partial social migration survived: rollback=%t err=%v", rolledBack, err)
	}
}

func TestPostgresOnlineStartupConnectsIdentityAndRankedQueue(t *testing.T) {
	dsn := accountTestDSN(t)
	gameFixture(t)
	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("ONLINE_PLAY_ENABLED", "true")
	handler, closeOnline := loadApplication(nil).onlineHandler(t.Context())
	defer closeOnline()
	first, a := accountCreated(t, accountRequest(handler, http.MethodPost, "/api/identity/create", struct{}{}, nil), 201)
	_, b := accountCreated(t, accountRequest(handler, http.MethodPost, "/api/identity/create", struct{}{}, nil), 201)
	if w := accountRequest(handler, http.MethodGet, "/api/h2h/profiles/"+first.Handle, nil, nil); w.Code != 200 {
		t.Fatalf("public profile: %d %s", w.Code, w.Body)
	}
	type queue struct {
		Status  string `json:"status"`
		MatchID string `json:"match_id"`
	}
	readQueue := func(method string, cookie *http.Cookie) queue {
		t.Helper()
		w := accountRequest(handler, method, "/api/h2h/queue", nil, cookie)
		var state queue
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &state) != nil {
			t.Fatalf("ranked queue: %d %s", w.Code, w.Body)
		}
		return state
	}
	if got := readQueue(http.MethodPost, a); got.Status != "waiting" || got.MatchID != "" {
		t.Fatalf("first player should wait: %+v", got)
	}
	matched := readQueue(http.MethodPost, b)
	if matched.Status != "matched" || matched.MatchID == "" || readQueue(http.MethodGet, a) != matched {
		t.Fatalf("both players should see the same assigned match: %+v", matched)
	}
	if w := accountRequest(handler, http.MethodGet, "/api/h2h/matches/"+matched.MatchID, nil, a); w.Code != 200 {
		t.Fatalf("open match: %d %s", w.Code, w.Body)
	}
}
