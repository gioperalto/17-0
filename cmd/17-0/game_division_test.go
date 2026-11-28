package main

import (
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
)

func TestDivisionChipUsesTheDrawnTeamsRivals(t *testing.T) {
	keys := []catalog.TeamKey{{Franchise: "NE", Season: 2007}, {Franchise: "MIA", Season: 2007}, {Franchise: "TB", Season: 2023}}
	ctx, err := catalog.LoadSeasonContext("../../release/season-context-v2.json.gz", "9d58913e51526d5c8367364bb78c32177329032c3ecc3748affcd2c3861fe73d", keys)
	if err != nil {
		t.Fatal(err)
	}
	api := gameAPI{seasonContext: ctx}
	for i, key := range keys {
		want := []gameDivision{{"AFC East", "easy"}, {"AFC East", "hard"}, {"NFC South", "easy"}}[i]
		if got := api.division(key, true); got == nil || *got != want {
			t.Errorf("%+v: got %+v want %+v", key, got, want)
		}
		if got := api.division(key, false); got == nil || got.Name != want.Name || got.Difficulty != "" {
			t.Errorf("undisclosed: %+v", got)
		}
	}
}

func TestDivisionChipCoversPlayableContext(t *testing.T) {
	var keys []catalog.TeamKey
	for _, key := range bundledNamingCatalog(t).Keys() {
		if key.Season >= 2002 {
			keys = append(keys, key)
		}
	}
	if len(keys) != 768 {
		t.Fatalf("got %d playable seasons", len(keys))
	}
	ctx, err := catalog.LoadSeasonContext("../../release/season-context-v2.json.gz", "9d58913e51526d5c8367364bb78c32177329032c3ecc3748affcd2c3861fe73d", keys)
	if err != nil {
		t.Fatal(err)
	}
	api := gameAPI{seasonContext: ctx}
	for _, key := range keys {
		if got := api.division(key, true); got == nil || got.Name == "" || got.Difficulty == "" {
			t.Errorf("missing division difficulty for %+v", key)
		}
	}
	withoutContext := gameAPI{}
	if got := withoutContext.division(keys[0], true); got == nil || got.Difficulty != "" {
		t.Errorf("expected only division name without context, got %+v", got)
	}
}
