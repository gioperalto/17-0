package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gioperalto/17-0/internal/nfldata"
)

func TestBuildAuditsMissingEvidenceWithoutInventingCandidates(t *testing.T) {
	s, err := nfldata.ReadSchedule(strings.NewReader("game_id,season,game_type,week,away_team,away_score,home_team,home_score\ng,2009,REG,1,NE,0,BUF,3\n"))
	if err != nil {
		t.Fatal(err)
	}
	player := "game_id,season,season_type,week,team,opponent_team,player_id,position,player_display_name,passing_yards,passing_tds,passing_interceptions,passing_2pt_conversions,carries,rushing_yards,rushing_tds,rushing_2pt_conversions,targets,receptions,receiving_yards,receiving_tds,receiving_2pt_conversions,sack_fumbles_lost,rushing_fumbles_lost,receiving_fumbles_lost,fg_att,fg_made,fg_missed,fg_blocked,fg_made_list,fg_missed_list,fg_blocked_list,pat_att,pat_made,pat_missed,pat_blocked\n" +
		"g,2009,REG,1,BUF,NE,p,QB,A Player,100" + strings.Repeat(",0", 19) + ",,,,0,0,0,0\n" +
		"g,2009,REG,1,BUF,NE,k,K,A Kicker" + strings.Repeat(",0", 16) + ",1,1,0,0,,,,0,0,0,0\n"
	team := "game_id,season,season_type,week,team,opponent_team,def_sacks,def_interceptions,fumble_recovery_opp,def_safeties,def_punt_blocks,def_pat_blocks,def_fg_blocks\ng,2009,REG,1,BUF,NE,0,0,0,0,0,0,0\n"
	pbp := "game_id,play_id,season,season_type,home_team,away_team,total_home_score,total_away_score,touchdown,td_team,posteam,punt_attempt,kickoff_attempt,field_goal_attempt,return_touchdown,return_team\ng,1,2009,REG,BUF,NE,3,0,,,,,,,,\n"
	injury := "season,game_type,team,week,gsis_id,report_status\n2009,REG,BUF,1,p,Questionable\n2009,REG,BUF,1,p,Out\n2009,REG,BUF,1,k,Out\n"
	build := func() (Catalog, SeasonAudit) {
		t.Helper()
		b := builder{schedule: s}
		if err := b.addSeason(2009, inputs{strings.NewReader(player), strings.NewReader(team), strings.NewReader(pbp), strings.NewReader(injury)}); err != nil {
			t.Fatal(err)
		}
		c, a, err := b.finish()
		if err != nil {
			t.Fatal(err)
		}
		return c, a[0]
	}
	c, a := build()
	if c.Version != 1 || len(c.Teams) != 2 || c.Teams[0].Franchise != "BUF" {
		t.Fatalf("catalog: %+v", c)
	}
	qb := c.Teams[0].Roles["QB"]
	if len(qb) != 1 || qb[0].Average != 4 || qb[0].OverallRank != 0 || !qb[0].Fallback || qb[0].Injury.Conflicts != 1 || qb[0].Injury.StatRows != 1 || len(qb[0].Injury.Statuses) != 0 {
		t.Fatalf("QB: %+v", qb)
	}
	if len(c.Teams[0].Roles["K"]) != 0 || len(c.Teams[1].Roles) != 0 {
		t.Fatalf("invented evidence: %+v", c)
	}
	if a.Games != 1 || a.DefenseBoxes != 1 || a.VerifiedPBP != 2 || a.KickerRows != 1 || a.Scored["K"] != 0 || len(a.NoComparison) != 6 || a.InjuryReports != 2 || a.InjuryConflicts != 1 || a.CandidateReports != 1 || a.InjuryTeams != 1 {
		t.Fatalf("audit: %+v", a)
	}
	c2, a2 := build()
	one, _ := json.Marshal([]any{c, a})
	two, _ := json.Marshal([]any{c2, a2})
	if string(one) != string(two) {
		t.Fatal("nondeterministic output")
	}
}

func TestBuildRejectsAnAssetOutsideItsInputRoot(t *testing.T) {
	input := t.TempDir()
	outside := filepath.Join(t.TempDir(), "source.csv")
	if err := os.WriteFile(outside, []byte("external input"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(input, "games.csv")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Build(input, 2000); err == nil || !strings.Contains(err.Error(), "escapes from parent") {
		t.Fatalf("external symlink was not rejected at open: %v", err)
	}
}

func TestCompleteScheduleRejectsPartialSeason(t *testing.T) {
	s, err := nfldata.ReadSchedule(strings.NewReader("game_id,season,game_type,week,away_team,away_score,home_team,home_score\ng,2026,REG,1,NE,0,BUF,3\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := validateSchedule(s, 2026); err == nil || !strings.Contains(err.Error(), "2026") {
		t.Fatalf("expected year-specific completeness error, got %v", err)
	}
}
