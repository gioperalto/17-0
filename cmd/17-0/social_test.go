package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSocialDisabled(t *testing.T) {
	mux := http.NewServeMux()
	registerSocial(mux, nil, nil)
	for _, route := range []struct{ method, path string }{
		{"GET", "/api/h2h/profiles/handle"}, {"GET", "/api/h2h/contacts"},
		{"PUT", "/api/h2h/contacts/handle"}, {"DELETE", "/api/h2h/contacts/handle"},
		{"GET", "/api/h2h/challenges"}, {"POST", "/api/h2h/challenges"},
		{"POST", "/api/h2h/challenges/id/accept"}, {"POST", "/api/h2h/challenges/id/decline"},
		{"POST", "/api/h2h/challenges/id/cancel"},
	} {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest(route.method, route.path, nil))
		if recorder.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s: got %d: %s", route.method, route.path, recorder.Code, recorder.Body)
		}
	}
}

func socialTestOpen(t *testing.T, makeMatch socialMatchCreator) (*accountHTTP, *http.ServeMux) {
	t.Helper()
	a, mux := accountTestOpen(t, accountTestDSN(t))
	for i := 0; i < 2; i++ {
		if err := migrateSocial(context.Background(), a.db); err != nil {
			t.Fatal(err)
		}
	}
	registerSocial(mux, a, makeMatch)
	return a, mux
}

func socialTestPlayer(t *testing.T, mux http.Handler) (string, *http.Cookie) {
	t.Helper()
	player, cookie := accountCreated(t, accountRequest(mux, "POST", "/api/identity/create", struct{}{}, nil), 201)
	return player.Handle, cookie
}

func TestPostgresSocialContactsArePrivate(t *testing.T) {
	_, mux := socialTestOpen(t, nil)
	a, alice := socialTestPlayer(t, mux)
	b, bob := socialTestPlayer(t, mux)
	base := "/api/h2h/contacts"
	checks := []struct {
		method, suffix string
		cookie         *http.Cookie
		code           int
		body           string
	}{
		{"GET", "", nil, 401, ""},
		{"PUT", "/" + b, nil, 401, ""},
		{"DELETE", "/" + b, nil, 401, ""},
		{"PUT", "/" + a, alice, 400, ""},
		{"PUT", "/missing", alice, 404, ""},
		{"PUT", "/" + b, alice, 204, ""},
		{"PUT", "/" + b, alice, 204, ""},
		{"GET", "", alice, 200, `{"contacts":[{"handle":"` + b + `"}]}`},
		{"GET", "", bob, 200, `{"contacts":[]}`},
		{"DELETE", "/" + a, bob, 204, ""},
		{"GET", "", alice, 200, `{"contacts":[{"handle":"` + b + `"}]}`},
		{"DELETE", "/" + b, alice, 204, ""},
		{"DELETE", "/" + b, alice, 204, ""},
		{"GET", "", alice, 200, `{"contacts":[]}`},
	}
	for _, test := range checks {
		w := accountRequest(mux, test.method, base+test.suffix, nil, test.cookie)
		if w.Code != test.code || (test.body != "" && w.Body.String() != test.body+"\n") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: got %d %s; want %d %s", test.method, test.suffix, w.Code, w.Body, test.code, test.body)
		}
	}
	request := httptest.NewRequest("PUT", "https://game.example"+base+"/"+b, nil)
	request.AddCookie(alice)
	request.Header.Set("Origin", "https://other.example")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, request)
	if w.Code != 403 {
		t.Fatalf("cross-origin contact mutation: %d %s", w.Code, w.Body)
	}
}

func TestPostgresSocialPublicProfileProjection(t *testing.T) {
	a, mux := socialTestOpen(t, nil)
	handle, cookie := socialTestPlayer(t, mux)
	backup := map[string]any{"version": 1, "handle": handle, "earned": map[string]any{
		"sixteen": map[string]any{"until": time.Now().Add(time.Hour).UnixMilli(), "url": "https://game.example/local-only"},
		"first":   map[string]any{"until": time.Now().Add(-time.Hour).UnixMilli()},
	}}
	if w := accountRequest(mux, "POST", "/api/identity/trophies/import", backup, cookie); w.Code != 200 {
		t.Fatalf("save browser badge: %d", w.Code)
	}
	profileURL := "/api/h2h/profiles/" + handle
	before := accountRequest(mux, "GET", profileURL, nil, nil)
	if before.Code != 200 || strings.Contains(before.Body.String(), "sixteen") {
		t.Fatalf("private import appeared publicly: %d %s", before.Code, before.Body)
	}
	backup["publish"] = true
	if w := accountRequest(mux, "POST", "/api/identity/trophies/import", backup, cookie); w.Code != 200 {
		t.Fatalf("publish browser badge: %d", w.Code)
	}
	if _, err := a.db.Exec(`UPDATE players SET score=1399, wins=2, losses=1 WHERE handle=$1`, handle); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(`INSERT INTO player_trophies(player_id, achievement_id, verified_at)
		SELECT id, 'perfect', now() FROM players WHERE handle=$1
		UNION ALL SELECT id, 'not-a-public-award', now() FROM players WHERE handle=$1`, handle); err != nil {
		t.Fatal(err)
	}
	w := accountRequest(mux, "GET", "/api/h2h/profiles/"+handle, nil, nil)
	var p map[string]any
	want := map[string]any{"handle": handle, "score": float64(1399), "tier": float64(2), "rank": float64(1), "league": "Rookie League", "wins": float64(2), "losses": float64(1), "achievements": []any{"perfect"}, "badges": []any{map[string]any{"id": "perfect", "name": "The Perfect Script", "source": "server"}, map[string]any{"id": "sixteen", "name": "One More Sunday", "source": "legacy"}}}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &p) != nil {
		t.Fatalf("public projection: %d %s", w.Code, w.Body)
	}
	if _, ok := p["pro"]; ok {
		want["pro"] = map[string]any{"league": "Garbage Time", "score": float64(1000), "wins": float64(0), "losses": float64(0), "rank": float64(1)}
	}
	if !reflect.DeepEqual(p, want) {
		t.Fatalf("public projection: %d %s", w.Code, w.Body)
	}
	if w := accountRequest(mux, "GET", "/api/h2h/profiles/no-such-profile", nil, nil); w.Code != 404 {
		t.Fatalf("unknown profile: %d %s", w.Code, w.Body)
	}
}
