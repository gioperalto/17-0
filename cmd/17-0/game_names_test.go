package main

import (
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
)

func bundledNamingCatalog(t *testing.T) *catalog.Index {
	t.Helper()
	release, err := os.Open("../../release/catalog.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer release.Close()
	gz, err := gzip.NewReader(release)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	raw, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	seed := filepath.Join(t.TempDir(), "catalog.json")
	if err := os.WriteFile(seed, raw, 0600); err != nil {
		t.Fatal(err)
	}
	idx, err := catalog.Load("", seed, "22f963da8044478d25789a8a389a83788f023130e8302a51d33a0837b1eaa0eb")
	if err != nil {
		t.Fatal(err)
	}
	return idx
}

func TestDraftUsesModernFranchiseLabels(t *testing.T) {
	was := catalog.TeamKey{Franchise: "WAS", Season: 2002}
	lv := catalog.TeamKey{Franchise: "LV", Season: 2002}
	idx := bundledNamingCatalog(t)
	api := &gameAPI{index: idx}
	state := gameState{Mode: "standard", State: draft.State{Franchise: was, Draw: lv}}
	view, err := api.view(state)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := view.Franchise, (gamePair{"WAS", 2002, "Washington Commanders"}); got != want {
		t.Errorf("franchise = %+v, want %+v", got, want)
	}
	wantDraw := gamePair{"LV", 2002, "Las Vegas Raiders"}
	if got := *view.Draw; got != wantDraw {
		t.Errorf("draw = %+v, want %+v", got, wantDraw)
	}
	if got := view.Previews["D/ST"][0]; got.Name != "Las Vegas Raiders D/ST" || got.ID != "D/ST:LV" {
		t.Errorf("defense preview = %+v", got)
	}
	if got, want := view.Previews["QB"][0].Name, idx.Candidates(lv, "QB")[0].Name; got != want {
		t.Errorf("player name = %q, want %q", got, want)
	}
	state.State.Roster[draft.DST] = draft.Selection{Draw: lv, ID: "D/ST:LV"}
	view, err = api.view(state)
	if err != nil {
		t.Fatal(err)
	}
	if got := view.Roster[draft.DST].Pick; got == nil || got.Draw != wantDraw || got.Player.Name != "Las Vegas Raiders D/ST" || got.Player.ID != "D/ST:LV" {
		t.Errorf("defense pick = %+v", got)
	}
	if got := idx.TeamName(lv); got != "Oakland Raiders" {
		t.Errorf("historical catalog changed: %q", got)
	}
}

func TestSeasonTimelineUsesModernOpponentLabels(t *testing.T) {
	idx := bundledNamingCatalog(t)
	kc := catalog.TeamKey{Franchise: "KC", Season: 2002}
	contexts, err := catalog.LoadSeasonContext("../../release/season-context-v2.json.gz", "76bf314944190d96ff657e4552211ad44cb78efbdd04aa8eb2b0e617ed807bf2", []catalog.TeamKey{kc})
	if err != nil {
		t.Fatal(err)
	}
	state := draft.State{Franchise: kc}
	for _, slot := range gameSlots {
		candidates := idx.Candidates(kc, slot.role)
		if slot.slot == draft.WR2 {
			candidates = candidates[1:]
		}
		state.Roster[slot.slot] = draft.Selection{Draw: kc, ID: candidates[0].ID}
	}
	season, err := playableSeasonRunner(idx, contexts)(state, [32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, game := range seasonTimeline(season, nil) {
		counts[game.Opponent]++
	}
	for _, name := range []string{"Las Vegas Raiders", "Los Angeles Chargers"} {
		if counts[name] != 2 {
			t.Errorf("%q appeared %d times, want 2; opponents: %v", name, counts[name], counts)
		}
	}
}
