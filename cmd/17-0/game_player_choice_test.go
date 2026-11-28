package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGameExplicitPlayerPick(t *testing.T) {
	srv := httptest.NewServer(gameFixture(t))
	defer srv.Close()
	standard, _ := postGame(t, srv.URL, "start", map[string]string{"mode": "standard"}, http.StatusOK)
	var previews map[string][]gamePlayer
	if err := json.Unmarshal(standard["previews"], &previews); err != nil || len(previews["WR1"]) < 2 {
		t.Fatal("missing alternative receiver fixture")
	}
	alt := previews["WR1"][1].ID
	pick := func(v map[string]json.RawMessage, slot, id string, status int) map[string]json.RawMessage {
		body := action(v, "slot", slot)
		body["player_id"] = id
		next, _ := postGame(t, srv.URL, "pick", body, status)
		return next
	}
	pick(standard, "QB", alt, http.StatusConflict)
	pick(standard, "WR1", "missing", http.StatusConflict)
	next := pick(standard, "WR1", alt, http.StatusOK)
	var roster []gameSlot
	if err := json.Unmarshal(next["roster"], &roster); err != nil || roster[2].Pick == nil || roster[2].Pick.Player.ID != alt {
		t.Fatal("wrong receiver selected")
	}
	pick(next, "WR2", alt, http.StatusConflict)
	pro, _ := postGame(t, srv.URL, "start", map[string]string{"mode": "pro"}, http.StatusOK)
	for _, id := range []string{alt, "missing"} {
		rejected := pick(pro, "WR1", id, http.StatusBadRequest)
		if string(rejected["error"]) != `"player_choice_unavailable"` || rejected["previews"] != nil || rejected["token"] != nil {
			t.Fatal("Pro must reject explicit picks without disclosing eligibility")
		}
	}
	postGame(t, srv.URL, "pick", action(pro, "slot", "WR1"), http.StatusOK)
}
