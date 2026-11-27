package nfldata

import (
	"strings"
	"testing"
)

const reportHeader = "season,game_type,team,week,gsis_id,report_status\n"
const reportSchedule = "game_id,season,game_type,week,away_team,away_score,home_team,home_score\n" +
	"old,2000,REG,1,SD,9,KC,10\n" +
	"one,2025,REG,1,LAC,17,KC,20\n" +
	"two,2025,REG,2,LAC,9,KC,10\n" +
	"three,2025,REG,3,LAC,3,KC,10\n"

func TestAvailabilityKeepsStatsAndReportsSeparate(t *testing.T) {
	s, err := ReadSchedule(strings.NewReader(reportSchedule))
	if err != nil {
		t.Fatal(err)
	}
	reports, err := s.ReadInjuryReports(strings.NewReader(reportHeader +
		"2025,REG,LAC,1,p1,Out\n2025,REG,LAC,2,p1,\n2025,POST,LAC,19,p1,Out\n"))
	if err != nil {
		t.Fatal(err)
	}
	key := StintKey{PlayerID: "p1", Season: 2025, Franchise: "LAC"}
	got := s.AvailabilityEvidence(key, []string{"two", "two", "old"}, reports)
	if len(got) != 3 || got[0].ReportStatus != "Out" || got[0].StatRow || !got[1].Reported || got[1].ReportStatus != "" || !got[1].StatRow || got[2].Reported || got[2].StatRow {
		t.Fatalf("unexpected evidence: %+v", got)
	}
	old := s.AvailabilityEvidence(StintKey{PlayerID: "p1", Season: 2000, Franchise: "LAC"}, nil, InjuryReports{})
	if len(old) != 1 || old[0].Reported || old[0].StatRow {
		t.Fatalf("unavailable reports must not imply anything: %+v", old)
	}
}

func TestReadInjuryReportsHandlesCancelledGameAndConflict(t *testing.T) {
	s, err := ReadSchedule(strings.NewReader(reportSchedule))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadInjuryReports(strings.NewReader(reportHeader + "2025,REG,LAC,4,p1,Out\n")); err == nil {
		t.Error("accepted unexpected orphan report")
	}
	r, err := s.ReadInjuryReports(strings.NewReader(reportHeader +
		"2025,REG,LAC,2,p1,Out\n2025,REG,LAC,2,p1,Questionable\n2022,REG,BUF,17,p2,Out\n"))
	if err != nil {
		t.Fatal(err)
	}
	g := s.AvailabilityEvidence(StintKey{"p1", 2025, "LAC"}, nil, r)[1]
	if !g.Reported || !g.ReportConflict || g.ReportStatus != "" {
		t.Fatalf("conflicting statuses should be unknown: %+v", g)
	}
}
