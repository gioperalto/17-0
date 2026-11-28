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

func TestDocumentedStaffingMatchesPackagedStints(t *testing.T) {
	var keys []catalog.TeamKey
	for _, key := range bundledNamingCatalog(t).Keys() {
		if key.Season >= 2002 {
			keys = append(keys, key)
		}
	}
	ctx, err := catalog.LoadSeasonContext("../../release/season-context-v2.json.gz", "9d58913e51526d5c8367364bb78c32177329032c3ecc3748affcd2c3861fe73d", keys)
	if err != nil {
		t.Fatal(err)
	}
	total, notes := 0, 0
	for _, key := range keys {
		row, ok := ctx.Lookup(key)
		if !ok {
			t.Fatalf("missing %+v", key)
		}
		v := leadershipView(key, row.Leadership)
		for _, stint := range v.Personnel {
			if stint.Name != "" {
				continue
			}
			total += stint.Games
			if len(v.PersonnelNotes) != 1 || v.PersonnelNotes[0].Label == "" || v.PersonnelNotes[0].Games != stint.Games {
				t.Errorf("unexplained staffing for %+v: %+v", key, stint)
			}
		}
		notes += len(v.PersonnelNotes)
	}
	if len(keys) != 768 || total != 53 || notes != len(documentedStaffing) || notes != 9 {
		t.Fatalf("coverage: %d seasons, %d games, %d notes", len(keys), total, notes)
	}
}
