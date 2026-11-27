package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
)

func TestGameContinuationFitsBodyLimit(t *testing.T) {
	// Bound even a full roster with a nonempty next draw and every ID
	// at the limit (including D/ST). Franchise codes are at most three
	// ASCII letters and catalog seasons are at most four digits.
	key := catalog.TeamKey{Season: 9999, Franchise: "BUF"}
	s := draft.State{Franchise: key, Draw: key, Rerolls: math.MaxUint8}
	for i := range s.Roster {
		// JSON escapes '<' to six bytes per input byte, its worst expansion.
		s.Roster[i] = draft.Selection{Draw: key, ID: strings.Repeat("<", catalog.MaxCandidateIDBytes)}
	}
	api := &gameAPI{}
	nonce := [gameNonceBytes]byte{}
	token, err := api.seal(gameState{
		Version: gameTokenVersion, Expires: math.MaxInt64, Mode: "standard", State: s,
		SeasonNonce: tokenEncoding.EncodeToString(nonce[:]),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range []map[string]string{
		{"token": token, "slot": "D/ST"},
		{"token": token, "control": "franchise_team"},
	} {
		body, err := json.Marshal(command)
		if err != nil {
			t.Fatal(err)
		}
		if len(body) > gameBodyLimit {
			t.Errorf("continuation body is %d bytes; limit is %d", len(body), gameBodyLimit)
		}
	}
}

func TestGameSevenPicks(t *testing.T) {
	srv := httptest.NewServer(gameFixture(t))
	defer srv.Close()
	for _, mode := range []string{"standard", "pro"} {
		t.Run(mode, func(t *testing.T) {
			v, _ := postGame(t, srv.URL, "start", map[string]string{"mode": mode}, 200)
			start := v
			v, _ = postGame(t, srv.URL, "reroll", action(v, "control", "franchise_team"), 200)
			if string(start["franchise"]) == string(v["franchise"]) || string(start["draw"]) != string(v["draw"]) {
				t.Fatal("Franchise reroll changed the wrong draw")
			}
			assertGameError(t, srv.URL, "reroll", action(v, "control", "franchise_team"), 409, "reroll_used")
			// An earlier authenticated token is still valid and branches off
			// without changing the state carried by the current token.
			branch, _ := postGame(t, srv.URL, "reroll", action(start, "control", "franchise_year"), 200)
			if string(branch["rerolls_used"]) != `{"franchise_team":false,"franchise_year":true,"player_team":false,"player_year":false}` {
				t.Fatal("branch inherited another history's reroll budget")
			}
			seen := map[string]bool{}
			for i, slot := range []string{"WR2", "WR1", "QB", "RB", "TE", "D/ST", "K"} {
				oldDraw := string(v["draw"])
				var previews map[string][]struct{ ID string }
				if mode == "standard" {
					if err := json.Unmarshal(v["previews"], &previews); err != nil {
						t.Fatal(err)
					}
					if len(previews[slot]) == 0 {
						t.Fatalf("missing preview for %s", slot)
					}
				}
				var raw string
				v, raw = postGame(t, srv.URL, "pick", action(v, "slot", slot), 200)
				var roster []struct {
					Slot string
					Pick *struct {
						Draw   json.RawMessage
						Player struct {
							ID, Name string
							Average  float64
							Rating   *float64
						}
					}
				}
				if err := json.Unmarshal(v["roster"], &roster); err != nil {
					t.Fatal(err)
				}
				if len(roster) != 7 {
					t.Fatal("wrong roster size")
				}
				count := 0
				found := false
				for _, entry := range roster {
					if entry.Pick == nil {
						continue
					}
					count++
					if entry.Slot == slot {
						found = true
						p := entry.Pick.Player
						if p.ID == "" || seen[p.ID] || p.Name == "" || p.Average != 12.5 || p.Rating == nil || string(entry.Pick.Draw) != oldDraw {
							t.Fatalf("bad revealed pick: %+v", entry)
						}
						seen[p.ID] = true
						if mode == "standard" && p.ID != previews[slot][0].ID {
							t.Fatal("pick did not match top eligible preview")
						}
					}
				}
				if !found {
					t.Fatal("requested roster slot was not filled")
				}
				if count != i+1 || string(v["franchise_locked"]) != "true" {
					t.Fatal("wrong progress or lock")
				}
				if mode == "pro" {
					if v["previews"] != nil || strings.Count(raw, `"average":`) != count {
						t.Fatal("Pro leaked unpicked stats")
					}
					payload, _, _ := strings.Cut(gameToken(t, v), ".")
					decoded, err := base64.RawURLEncoding.DecodeString(payload)
					if err != nil || strings.Contains(string(decoded), "candidate") {
						t.Fatal("unexpected token contents")
					}
				}
				if i == 0 {
					assertGameError(t, srv.URL, "reroll", action(v, "control", "franchise_year"), 409, "franchise_locked")
					assertGameError(t, srv.URL, "pick", action(v, "slot", slot), 409, "pick_unavailable")
					before := v
					v, _ = postGame(t, srv.URL, "reroll", action(v, "control", "player_year"), 200)
					if string(before["franchise"]) != string(v["franchise"]) || string(before["draw"]) == string(v["draw"]) || string(before["roster"]) != string(v["roster"]) {
						t.Fatal("Player reroll changed the wrong state")
					}
					assertGameError(t, srv.URL, "reroll", action(v, "control", "player_year"), 409, "reroll_used")
					v, _ = postGame(t, srv.URL, "reroll", action(v, "control", "player_team"), 200)
					if mode == "pro" && v["previews"] != nil {
						t.Fatal("Pro reroll leaked previews")
					}
				}
			}
			if len(seen) != 7 || string(v["complete"]) != "true" || string(v["draw"]) != "null" || v["previews"] != nil {
				t.Fatal("incorrect completed state")
			}
			assertGameError(t, srv.URL, "pick", action(v, "slot", "QB"), 409, "draft_complete")
			assertGameError(t, srv.URL, "reroll", action(v, "control", "player_team"), 409, "draft_complete")
		})
	}
}

func gameToken(t *testing.T, v map[string]json.RawMessage) string {
	t.Helper()
	var token string
	if err := json.Unmarshal(v["token"], &token); err != nil || token == "" {
		t.Fatal("missing token")
	}
	return token
}

func action(v map[string]json.RawMessage, field, value string) map[string]any {
	return map[string]any{"token": v["token"], field: value}
}

func assertGameError(t *testing.T, host, path string, data any, status int, code string) {
	t.Helper()
	v, _ := postGame(t, host, path, data, status)
	if len(v) != 1 || string(v["error"]) != fmt.Sprintf("%q", code) {
		t.Fatalf("unexpected error: %s", v["error"])
	}
}

func TestGameRejectsModifiedMode(t *testing.T) {
	srv := httptest.NewServer(gameFixture(t))
	defer srv.Close()
	v, _ := postGame(t, srv.URL, "start", map[string]string{"mode": "pro"}, http.StatusOK)
	token := gameToken(t, v)
	payload, tag, _ := strings.Cut(token, ".")
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(raw), `"mode":"pro"`, `"mode":"standard"`, 1)
	if changed == string(raw) {
		t.Fatal("did not modify mode")
	}
	assertGameError(t, srv.URL, "pick", map[string]string{"token": base64.RawURLEncoding.EncodeToString([]byte(changed)) + "." + tag, "slot": "QB"}, 400, "invalid_token")
	assertGameError(t, srv.URL, "pick", map[string]any{"token": v["token"], "slot": "QB", "mode": "standard"}, 400, "invalid_json")
}
