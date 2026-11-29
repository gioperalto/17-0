package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Every test gets its own schema on a real PostgreSQL server.
func accountTestDSN(t *testing.T) string {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("set TEST_DATABASE_URL to run the PostgreSQL account tests")
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal("invalid TEST_DATABASE_URL")
	}
	db, err := sql.Open("pgx", raw)
	if err != nil {
		t.Fatal("cannot open test database")
	}
	t.Cleanup(func() { db.Close() })
	schema := fmt.Sprintf("account_test_%d", time.Now().UnixNano())
	if _, err := db.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

func accountTestOpen(t *testing.T, dsn string) (*accountHTTP, *http.ServeMux) {
	t.Helper()
	a, err := openAccounts(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.close)
	mux := http.NewServeMux()
	a.register(mux)
	return a, mux
}

func accountRequest(mux http.Handler, method, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	r := httptest.NewRequest(method, "https://game.example"+path, bytes.NewReader(data))
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func TestPostgresSignupBudgetSharedAcrossInstances(t *testing.T) {
	dsn := accountTestDSN(t)
	a, left := accountTestOpen(t, dsn)
	_, right := accountTestOpen(t, dsn)
	results := make(chan int, 24)
	for i := range 24 {
		go func() {
			mux := left
			if i%2 == 1 {
				mux = right
			}
			r := accountRequest(mux, "POST", "/api/identity/create", struct{}{}, nil)
			if r.Code == 429 && r.Header().Get("Retry-After") == "" {
				results <- 0
				return
			}
			results <- r.Code
		}()
	}
	var created, limited int
	for range 24 {
		switch status := <-results; status {
		case 201:
			created++
		case 429:
			limited++
		default:
			t.Errorf("unexpected signup response: %d", status)
		}
	}
	var players, sessions int
	if err := a.db.QueryRow(`SELECT (SELECT count(*) FROM players), (SELECT count(*) FROM player_sessions)`).Scan(&players, &sessions); err != nil {
		t.Fatal(err)
	}
	if created != 20 || limited != 4 || players != created || sessions != created {
		t.Fatalf("created=%d limited=%d players=%d sessions=%d", created, limited, players, sessions)
	}
}

func TestPostgresSignupDailyBudgetExpires(t *testing.T) {
	a, mux := accountTestOpen(t, accountTestDSN(t))
	if _, err := a.db.Exec(`INSERT INTO account_signups(created_at) SELECT clock_timestamp()-interval '1 hour' FROM generate_series(1,300)`); err != nil {
		t.Fatal(err)
	}
	if w := accountRequest(mux, "POST", "/api/identity/create", struct{}{}, nil); w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatalf("daily limit: status=%d retry=%s", w.Code, w.Header().Get("Retry-After"))
	}
	if _, err := a.db.Exec(`UPDATE account_signups SET created_at=clock_timestamp()-interval '25 hours'`); err != nil {
		t.Fatal(err)
	}
	accountCreated(t, accountRequest(mux, "POST", "/api/identity/create", struct{}{}, nil), 201)
	var remaining int
	if err := a.db.QueryRow(`SELECT count(*) FROM account_signups`).Scan(&remaining); err != nil || remaining != 1 {
		t.Fatalf("did not prune expired signup rows: rows=%d err=%v", remaining, err)
	}
}

func TestPostgresPermanentTrophies(t *testing.T) {
	dsn := accountTestDSN(t)
	a, mux := accountTestOpen(t, dsn)
	owner, cookie := accountCreated(t, accountRequest(mux, "POST", "/api/identity/create", struct{}{}, nil), 201)
	_, other := accountCreated(t, accountRequest(mux, "POST", "/api/identity/create", struct{}{}, nil), 201)
	backup := map[string]any{"version": 1, "theme": "dynasty", "earned": map[string]any{
		"perfect": map[string]any{"until": time.Now().Add(time.Hour).UnixMilli(), "url": "https://example.com/irrelevant"},
		"first":   map[string]any{"until": time.Now().Add(-time.Hour).UnixMilli()},
		"unknown": map[string]any{"until": time.Now().Add(time.Hour).UnixMilli()},
	}}
	var firstUnlock string
	backup["handle"] = owner.Handle
	if w := accountRequest(mux, "GET", "/api/identity/trophies?handle="+owner.Handle, nil, other); w.Code != 409 {
		t.Fatalf("stale account handle should reject private trophy read, got %d", w.Code)
	}
	if w := accountRequest(mux, "POST", "/api/identity/trophies/import", backup, other); w.Code != 409 {
		t.Fatalf("stale account handle should reject migration, got %d", w.Code)
	}
	for range 2 {
		w := accountRequest(mux, "POST", "/api/identity/trophies/import", backup, cookie)
		var imported []struct {
			ID, Source string
			UnlockedAt string `json:"unlocked_at"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &imported) != nil || len(imported) != 1 || imported[0].ID != "perfect" || imported[0].Source != "legacy" || imported[0].UnlockedAt == "" {
			t.Fatalf("import returned %d %s", w.Code, w.Body)
		}
		if firstUnlock != "" && firstUnlock != imported[0].UnlockedAt {
			t.Fatal("repeated import changed unlock time")
		}
		firstUnlock = imported[0].UnlockedAt
	}
	cross := httptest.NewRequest("POST", "https://game.example/api/draft/results", nil)
	cross.AddCookie(other)
	otherID, ok := a.current(cross)
	if !ok {
		t.Fatal("other account missing")
	}
	r := httptest.NewRequest("POST", "https://game.example/api/draft/results", nil)
	r.AddCookie(cookie)
	id, ok := a.current(r)
	if !ok || id == otherID {
		t.Fatal("authenticated identities not isolated")
	}
	if err := a.persistAwards(cross, id, []achievement{{ID: "homecoming"}}, nil); err == nil {
		t.Fatal(err)
	}
	if err := a.persistAwards(r, otherID, []achievement{{ID: "homecoming"}}, nil); err == nil {
		t.Fatal(err)
	}
	if err := a.persistAwards(r, id, nil, &gameResults{Achievements: []achievement{{ID: "perfect"}, {ID: "first"}, {ID: "first"}}}); err != nil {
		t.Fatal(err)
	}
	a.close()
	_, mux = accountTestOpen(t, dsn)
	w := accountRequest(mux, "GET", "/api/identity/trophies", nil, cookie)
	var got []struct{ ID, Source string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got) != 2 || got[0].ID != "first" || got[1].ID != "perfect" || got[0].Source != "server" || got[1].Source != "server" {
		t.Fatalf("trophies returned %d %s", w.Code, w.Body)
	}
	if w := accountRequest(mux, "GET", "/api/identity/trophies", nil, other); w.Code != 200 || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("trophies leaked to other account: %d %s", w.Code, w.Body)
	}
	if w := accountRequest(mux, "POST", "/api/identity/trophies/import", backup, nil); w.Code != 401 {
		t.Fatalf("unauthenticated import: %d", w.Code)
	}
}

func TestPostgresIdentityRejectsCrossOriginAndExpiredSession(t *testing.T) {
	a, mux := accountTestOpen(t, accountTestDSN(t))
	r := httptest.NewRequest(http.MethodPost, "https://game.example/api/identity/create", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://other.example")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || len(w.Result().Cookies()) != 0 {
		t.Fatalf("cross-origin response: %d", w.Code)
	}
	var count int
	if err := a.db.QueryRow(`SELECT count(*) FROM players`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("cross-origin request created an account: %d, %v", count, err)
	}
	_, cookie := accountCreated(t, accountRequest(mux, "POST", "/api/identity/create", struct{}{}, nil), 201)
	if _, err := a.db.Exec(`UPDATE player_sessions SET expires_at=now()-interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if w := accountRequest(mux, "GET", "/api/identity/me", nil, cookie); w.Code != 401 {
		t.Fatalf("expired session returned %d", w.Code)
	}
}

func TestPostgresHandleCollisionRetries(t *testing.T) {
	a, mux := accountTestOpen(t, accountTestDSN(t))
	if w := accountRequest(mux, "POST", "/api/identity/create", map[string]string{"handle": "chosen-name"}, nil); w.Code != 400 {
		t.Fatalf("client-chosen handle was not rejected: %d", w.Code)
	}
	first, _ := accountCreated(t, accountRequest(mux, "POST", "/api/identity/create", struct{}{}, nil), 201)
	format := regexp.MustCompile(`^[a-z]+-[a-z]+-[0-9a-f]{8}$`)
	if !format.MatchString(first.Handle) {
		t.Fatalf("expected a generated two-word handle, got %q", first.Handle)
	}
	// Force exactly one collision without changing the production generator.
	if _, err := a.db.Exec(`CREATE SEQUENCE test_handle_collision;
		CREATE FUNCTION test_force_collision() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF nextval('test_handle_collision')=1 THEN
				SELECT handle INTO NEW.handle FROM players LIMIT 1;
			END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER test_force_collision BEFORE INSERT ON players FOR EACH ROW EXECUTE FUNCTION test_force_collision()`); err != nil {
		t.Fatal(err)
	}
	second, _ := accountCreated(t, accountRequest(mux, "POST", "/api/identity/create", struct{}{}, nil), 201)
	if !format.MatchString(second.Handle) {
		t.Fatalf("collision retry returned an invalid handle: %q", second.Handle)
	}
	if first.Handle == second.Handle {
		t.Fatal("handle is not unique")
	}
	var attempts int
	if err := a.db.QueryRow(`SELECT last_value FROM test_handle_collision`).Scan(&attempts); err != nil || attempts != 2 {
		t.Fatalf("expected two handle attempts, got %d (%v)", attempts, err)
	}
}

func TestPostgresMigrationRollsBackOnFailure(t *testing.T) {
	dsn := accountTestDSN(t)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE player_sessions (sentinel integer)`); err != nil {
		t.Fatal(err)
	}
	if a, err := openAccounts(context.Background(), dsn); err == nil {
		a.close()
		t.Fatal("migration accepted conflicting table")
	}
	var versionExists, playersExist bool
	if err := db.QueryRow(`SELECT to_regclass('account_schema_version') IS NOT NULL, to_regclass('players') IS NOT NULL`).Scan(&versionExists, &playersExist); err != nil || versionExists || playersExist {
		t.Fatalf("migration left partial schema: versions=%v players=%v err=%v", versionExists, playersExist, err)
	}
	if _, err := db.Exec(`DROP TABLE player_sessions`); err != nil {
		t.Fatal(err)
	}
	accountTestOpen(t, dsn)
	accountTestOpen(t, dsn) // A second launch validates the existing migration.
}

type testAccount struct {
	Handle       string `json:"handle"`
	RecoveryCode string `json:"recovery_code"`
}

func accountCreated(t *testing.T, w *httptest.ResponseRecorder, status int) (testAccount, *http.Cookie) {
	t.Helper()
	var public testAccount
	cookies := w.Result().Cookies()
	if w.Code != status || json.Unmarshal(w.Body.Bytes(), &public) != nil || public.Handle == "" || public.RecoveryCode == "" || len(cookies) != 1 {
		t.Fatalf("expected account, recovery code and cookie; status=%d cookies=%d", w.Code, len(cookies))
	}
	c := cookies[0]
	if c.Name != "__Host-17-0-session" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" || c.Value == public.RecoveryCode || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("insecure account response")
	}
	return public, c
}

func TestPostgresAccountRecoveryAcrossRestart(t *testing.T) {
	dsn := accountTestDSN(t)
	a, mux := accountTestOpen(t, dsn)
	acct, cookie := accountCreated(t, accountRequest(mux, "POST", "/api/identity/create", struct{}{}, nil), 201)
	a.close()
	_, mux = accountTestOpen(t, dsn)
	who := accountRequest(mux, "GET", "/api/identity/me", nil, cookie)
	if who.Code != 200 || !strings.Contains(who.Body.String(), acct.Handle) || strings.Contains(who.Body.String(), acct.RecoveryCode) {
		t.Fatalf("unexpected identity response status %d", who.Code)
	}
	const recoverPath = "/api/identity/recover"
	const confirmPath = recoverPath + "/confirm"
	oldCode := map[string]string{"recovery_code": acct.RecoveryCode}
	// Discard the first response as if connectivity dropped after commit.
	if w := accountRequest(mux, "POST", recoverPath, oldCode, nil); w.Code != 200 {
		t.Fatalf("first recovery: %d", w.Code)
	}
	if w := accountRequest(mux, "GET", "/api/identity/me", nil, cookie); w.Code != 200 {
		t.Fatalf("old session revoked before confirmation: %d", w.Code)
	}
	replacement, next := accountCreated(t, accountRequest(mux, "POST", recoverPath, oldCode, nil), 200)
	if replacement.Handle != acct.Handle || replacement.RecoveryCode == acct.RecoveryCode {
		t.Fatal("recovery changed handle or did not rotate code")
	}
	if w := accountRequest(mux, "GET", "/api/identity/me", nil, next); w.Code != 401 {
		t.Fatalf("pending recovery was authenticated: %d", w.Code)
	}
	newCode := map[string]string{"recovery_code": replacement.RecoveryCode}
	if w := accountRequest(mux, "POST", confirmPath, newCode, cookie); w.Code != 401 {
		t.Fatalf("unrelated session confirmed recovery: %d", w.Code)
	}
	results := make(chan int, 2)
	for range 2 {
		go func() { results <- accountRequest(mux, "POST", confirmPath, newCode, next).Code }()
	}
	for range 2 {
		if status := <-results; status != 200 {
			t.Fatalf("recovery confirmation (including retry): %d", status)
		}
	}
	if w := accountRequest(mux, "GET", "/api/identity/me", nil, next); w.Code != 200 {
		t.Fatalf("confirmed session not authenticated: %d", w.Code)
	}
	if w := accountRequest(mux, "GET", "/api/identity/me", nil, cookie); w.Code != 401 {
		t.Fatalf("old session remains valid: %d", w.Code)
	}
	if w := accountRequest(mux, "POST", "/api/identity/recover", map[string]string{"recovery_code": acct.RecoveryCode}, nil); w.Code != 401 {
		t.Fatalf("old recovery code remains valid: %d", w.Code)
	}
	if w := accountRequest(mux, "POST", "/api/identity/logout", struct{}{}, next); w.Code != 200 {
		t.Fatalf("logout status %d", w.Code)
	}
	if w := accountRequest(mux, "GET", "/api/identity/me", nil, next); w.Code != 401 {
		t.Fatalf("logged-out session remains valid: %d", w.Code)
	}
}
