package main

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/headtohead"
)

func TestH2HDraftDisplayDisclosure(t *testing.T) {
	gameFixture(t)
	index, err := catalog.Load("", os.Getenv("CATALOG_SEED_PATH"), os.Getenv("CATALOG_SEED_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	key := catalog.TeamKey{Franchise: "BUF", Season: 2002}
	context, err := catalog.LoadSeasonContext("../../release/season-context-v2.json.gz", "9d58913e51526d5c8367364bb78c32177329032c3ecc3748affcd2c3861fe73d", []catalog.TeamKey{key})
	if err != nil {
		t.Fatal(err)
	}
	api := h2hAPI{catalog: index, presentation: &gameAPI{
		index: index, seasonContext: context,
		franchiseRatingInputs: map[catalog.TeamKey]franchiseRatingInputs{key: {ownership: 50, coaching: 60}},
	}}
	view := headtohead.View{Mode: headtohead.Standard, Draft: draft.State{Franchise: key, Draw: key}}
	qb := index.Candidates(key, "QB")[0]
	view.Draft.Roster[draft.QB] = draft.Selection{Draw: key, ID: qb.ID}
	standard := api.view(view)
	if players := standard.Draft.Choices["WR2"]; len(players) != 2 || players[0].Rating == nil || players[0].InjuryRisk == "" {
		t.Fatalf("Standard should include rated player previews with injury bands: %+v", players)
	}
	if standard.Draft.Roster[draft.QB].Pick.Player.InjuryRisk == "" || standard.Draft.Leadership == nil || standard.Draft.FranchiseRatings == nil || standard.Draft.Division.Difficulty == "" {
		t.Fatal("Standard should show picked-player injury bands and franchise context")
	}
	view.Mode = headtohead.Pro
	pro := api.view(view)
	raw, err := json.Marshal(pro)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Draft  map[string]json.RawMessage `json:"draft"`
		Result json.RawMessage            `json:"result"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if len(pro.Draft.Choices) != 0 || pro.Draft.EligibleSlots == nil || len(*pro.Draft.EligibleSlots) == 0 || pro.Draft.Division == nil || pro.Draft.Division.Difficulty != "" || pro.Draft.Roster[draft.QB].Pick.Player.InjuryRisk != "" {
		t.Fatalf("Pro should only expose blind slot availability, division name and locked players: %s", raw)
	}
	if payload.Draft["franchise_ratings"] != nil || payload.Draft["leadership"] != nil || payload.Result != nil {
		t.Fatalf("Pro disclosed hidden franchise context or a result: %s", raw)
	}
	for i := range view.Draft.Roster {
		candidates := index.Candidates(key, headtohead.Role(i))
		selected := candidates[0]
		if i == int(draft.WR2) {
			selected = candidates[1]
		}
		view.Draft.Roster[i] = draft.Selection{Draw: key, ID: selected.ID}
	}
	locked := api.view(view)
	if locked.Draft.FranchiseRatings == nil || locked.Draft.Leadership == nil || locked.Result != nil || locked.Draft.Draw != nil {
		t.Fatalf("Pro should reveal own franchise context after the final pick without a result: %+v", locked)
	}
	opponent := catalog.TeamKey{Franchise: "MIA", Season: 1984}
	view.Result = &headtohead.Result{OpponentDraft: draft.State{Franchise: opponent}}
	settled, err := json.Marshal(api.view(view))
	if err != nil {
		t.Fatal(err)
	}
	var completed struct {
		Result struct {
			OpponentFranchise gamePair `json:"opponent_franchise"`
		} `json:"result"`
	}
	if err := json.Unmarshal(settled, &completed); err != nil {
		t.Fatal(err)
	}
	if completed.Result.OpponentFranchise != pair(opponent) {
		t.Fatalf("settled result should include the opponent's own franchise: %+v", completed.Result)
	}
}
