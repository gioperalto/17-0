package nfldata

import (
	"fmt"
	"io"
)

const injuryColumns = "season game_type team week gsis_id report_status"

type reportKey struct {
	stint StintKey
	game  string
}

// InjuryReports holds reported statuses, not an injury or participation model.
// An empty status means a row existed without a game status (e.g. practice only).
type InjuryReports struct{ entries map[reportKey]gameReport }

type gameReport struct {
	status   string
	conflict bool
}

// Coverage counts distinct joinable player/franchise/games and teams represented.
func (r InjuryReports) Coverage() (reports, conflicts, teams int) {
	franchises := make(map[string]bool)
	for key, report := range r.entries {
		franchises[key.stint.Franchise] = true
		if report.conflict {
			conflicts++
		}
	}
	return len(r.entries), conflicts, len(franchises)
}

func (s *Schedule) ReadInjuryReports(r io.Reader) (InjuryReports, error) {
	rows, err := readTable(r, injuryColumns)
	if err != nil {
		return InjuryReports{}, err
	}
	out := InjuryReports{entries: make(map[reportKey]gameReport)}
	for _, row := range rows {
		if row["game_type"] != "REG" {
			continue
		}
		year, err := nonnegative(row, "season")
		if err != nil || year < 2009 {
			return InjuryReports{}, fmt.Errorf("invalid injury report season %q", row["season"])
		}
		week, err := nonnegative(row, "week")
		if err != nil || week == 0 {
			return InjuryReports{}, fmt.Errorf("invalid injury report week %q", row["week"])
		}
		team, err := ResolveTeam(year, row["team"])
		if err != nil {
			return InjuryReports{}, err
		}
		game, ok := s.byWeek[teamWeek{teamSeason{year, team.Franchise}, week}]
		if !ok {
			// The 2022 Buffalo–Cincinnati game was cancelled after reports were issued.
			if year == 2022 && week == 17 && (team.Franchise == "BUF" || team.Franchise == "CIN") {
				continue
			}
			return InjuryReports{}, fmt.Errorf("injury report for %s %d week %d has no completed game", team.Franchise, year, week)
		}
		id := row["gsis_id"]
		if missing(id) {
			continue // unjoinable reports cannot be attributed to a player
		}
		key := reportKey{StintKey{id, year, team.Franchise}, game.GameID}
		status := row["report_status"]
		if missing(status) {
			status = ""
		}
		if prior, exists := out.entries[key]; exists && (prior.conflict || prior.status != status) {
			out.entries[key] = gameReport{conflict: true}
		} else {
			out.entries[key] = gameReport{status: status}
		}
	}
	return out, nil
}

// AvailabilityGame captures independent observations. Missing observations do
// not imply injury, inactivity, or even which team employed the player that week.
type AvailabilityGame struct {
	GameID         string
	StatRow        bool
	Reported       bool
	ReportStatus   string
	ReportConflict bool
}

func (s *Schedule) AvailabilityEvidence(stint StintKey, statGameIDs []string, reports InjuryReports) []AvailabilityGame {
	observed := make(map[string]bool, len(statGameIDs))
	for _, id := range statGameIDs {
		observed[id] = true
	}
	games := s.byTeam[teamSeason{stint.Season, stint.Franchise}]
	out := make([]AvailabilityGame, 0, len(games))
	for _, game := range games {
		report, reported := reports.entries[reportKey{stint, game.GameID}]
		out = append(out, AvailabilityGame{
			GameID: game.GameID, StatRow: observed[game.GameID], Reported: reported,
			ReportStatus: report.status, ReportConflict: report.conflict,
		})
	}
	return out
}
