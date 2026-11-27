package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSeasonSeedSurvivesStatelessDraftCommands(t *testing.T) {
	srv := httptest.NewServer(gameFixture(t))
	defer srv.Close()
	state := func(view map[string]json.RawMessage) gameState {
		t.Helper()
		var token string
		if err := json.Unmarshal(view["token"], &token); err != nil {
			t.Fatal(err)
		}
		payload, _, _ := strings.Cut(token, ".")
		data, err := tokenEncoding.DecodeString(payload)
		if err != nil {
			t.Fatal(err)
		}
		var state gameState
		if err := json.Unmarshal(data, &state); err != nil {
			t.Fatal(err)
		}
		if nonce, err := tokenEncoding.DecodeString(state.SeasonNonce); err != nil || len(nonce) != 16 {
			t.Fatal("continuation lacks a valid season nonce")
		}
		return state
	}
	first, _ := postGame(t, srv.URL, "start", map[string]string{"mode": "pro"}, 200)
	second, _ := postGame(t, srv.URL, "start", map[string]string{"mode": "pro"}, 200)
	rerolled, _ := postGame(t, srv.URL, "reroll", action(first, "control", "franchise_team"), 200)
	picked, _ := postGame(t, srv.URL, "pick", action(rerolled, "slot", "QB"), 200)
	a, b, c, d := state(first), state(second), state(rerolled), state(picked)
	api := &gameAPI{key: [32]byte{1}}
	seed := api.seasonSeed(a)
	if a.SeasonNonce == b.SeasonNonce || seed == api.seasonSeed(b) || seed != api.seasonSeed(c) || seed != api.seasonSeed(d) {
		t.Fatal("new drafts must get distinct season seeds; commands must keep the original seed")
	}
	other := &gameAPI{key: [32]byte{2}}
	if seed == other.seasonSeed(a) {
		t.Fatal("season seed must depend on the server key")
	}
}
