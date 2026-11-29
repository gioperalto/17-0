package main

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
)

func TestPostgresSoloAwardsFollowDraftOwner(t *testing.T) {
	t.Run("normal start", func(t *testing.T) { testSoloAwardSaveRetry(t, false) })
	t.Run("account lookup unavailable at start", func(t *testing.T) { testSoloAwardSaveRetry(t, true) })
}

func testSoloAwardSaveRetry(t *testing.T, startOutage bool) {
	t.Helper()
	a, mux := accountTestOpen(t, accountTestDSN(t))
	gameFixture(t)
	index, err := catalog.Load("", os.Getenv("CATALOG_SEED_PATH"), os.Getenv("CATALOG_SEED_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	api, err := newGameAPI(index)
	if err != nil {
		t.Fatal(err)
	}
	api.runSeason = perfectSeason
	api.accounts = a
	registerGame(mux, api)
	_, owner := accountCreated(t, accountRequest(mux, "POST", "/api/identity/create", struct{}{}, nil), 201)
	_, other := accountCreated(t, accountRequest(mux, "POST", "/api/identity/create", struct{}{}, nil), 201)
	if startOutage {
		if _, err := a.db.Exec(`ALTER TABLE player_sessions RENAME TO test_offline_sessions`); err != nil {
			t.Fatal(err)
		}
	}
	w := accountRequest(mux, "POST", "/api/draft/start", map[string]string{"mode": "pro"}, owner)
	if startOutage {
		if _, err := a.db.Exec(`ALTER TABLE test_offline_sessions RENAME TO player_sessions`); err != nil {
			t.Fatal(err)
		}
	}
	var v gameResponse
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil || v.Token == "" {
		t.Fatalf("draft start: %d", w.Code)
	}
	for _, slot := range gameSlots {
		w = accountRequest(mux, "POST", "/api/draft/pick", map[string]string{"token": v.Token, "slot": slot.name}, other)
		v = gameResponse{}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil || v.Token == "" {
			t.Fatalf("draft pick: %d", w.Code)
		}
	}
	if w := accountRequest(mux, "GET", "/api/identity/trophies", nil, other); w.Code != 200 || w.Body.String() != "[]\n" {
		t.Fatalf("different player received trophies: %d %s", w.Code, w.Body)
	}
	// Only the authenticated owner can persist this server-issued solo result.
	if _, err := a.db.Exec(`ALTER TABLE player_trophies RENAME TO test_offline_trophies`); err != nil {
		t.Fatal(err)
	}
	w = accountRequest(mux, "POST", "/api/draft/results", map[string]string{"token": v.Token}, owner)
	var first struct {
		Results *gameResults `json:"results"`
		Save    string       `json:"account_trophy_save"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &first) != nil || first.Results == nil || first.Save != "retry" {
		t.Fatalf("expected season results and retry warning, got HTTP %d, save=%q", w.Code, first.Save)
	}
	if _, err := a.db.Exec(`ALTER TABLE test_offline_trophies RENAME TO player_trophies`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		w = accountRequest(mux, "POST", "/api/draft/results", map[string]string{"token": v.Token}, owner)
		var saved struct {
			Save string `json:"account_trophy_save"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &saved) != nil || saved.Save != "saved" {
			t.Fatalf("results: %d", w.Code)
		}
	}
	w = accountRequest(mux, "GET", "/api/identity/trophies", nil, owner)
	var trophies []struct{ ID, Source string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &trophies) != nil {
		t.Fatalf("read trophies: %d", w.Code)
	}
	count := 0
	for _, trophy := range trophies {
		if trophy.ID == "perfect" && trophy.Source == "server" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected one permanent perfect trophy, got %v", trophies)
	}
}
