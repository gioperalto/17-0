package main

import (
	"github.com/gioperalto/17-0/internal/catalog"
	"testing"
)

func TestDocumentedStaffingOnlyExplainsExactUnnamedStint(t *testing.T) {
	key := catalog.TeamKey{Franchise: "DET", Season: 2020}
	row := catalog.LeadershipSummary{Personnel: []catalog.LeadershipStint{{FirstWeek: 13, LastWeek: 17, Games: 5}}}
	got := leadershipView(key, row)
	if len(got.PersonnelNotes) != 1 || got.PersonnelNotes[0].Games != 5 || got.PersonnelNotes[0].Source == "" || got.Personnel[0].Name != "" {
		t.Fatalf("bad staffing provenance: %+v", got)
	}
	row.Personnel[0].Name = "Named GM"
	if got := leadershipView(key, row); len(got.PersonnelNotes) != 0 {
		t.Fatal("staffing note overrode named assignee")
	}
	row.Personnel[0].Name = ""
	row.Personnel[0].Games = 4
	if got := leadershipView(key, row); len(got.PersonnelNotes) != 0 {
		t.Fatal("staffing note applied to different stint")
	}
}

func TestSharedStaffingMatchesPackagedStints(t *testing.T) {
	keys := make([]catalog.TeamKey, 0, len(sharedStaffing))
	for key := range sharedStaffing {
		keys = append(keys, key)
	}
	ctx, err := catalog.LoadSeasonContext("../../release/season-context-v2.json.gz", "9d58913e51526d5c8367364bb78c32177329032c3ecc3748affcd2c3861fe73d", keys)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		row, ok := ctx.Lookup(key)
		if !ok || len(leadershipView(key, row.Leadership).PersonnelNotes) != 1 {
			t.Errorf("no packaged stint for %+v", key)
		}
	}
}
