// Package catalog builds, validates and indexes derived draft data.
package catalog

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"slices"

	"github.com/gioperalto/17-0/internal/nfldata"
	"github.com/gioperalto/17-0/internal/scoring"
)

var roles = [...]string{"QB", "RB", "WR", "TE", "K", "D/ST"}

type Catalog struct {
	Version int    `json:"version"`
	Teams   []Team `json:"teams"`
}

type Team struct {
	Season    int                    `json:"season"`
	Franchise string                 `json:"franchise"`
	Name      string                 `json:"name"`
	Roles     map[string][]Candidate `json:"roles"`
}

type Candidate struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Games       int             `json:"games"`
	Average     float64         `json:"average"`
	Floor       float64         `json:"floor"`
	Ceiling     float64         `json:"ceiling"`
	Rating      *float64        `json:"rating,omitempty"`
	OverallRank int             `json:"rank,omitempty"`
	Fallback    bool            `json:"fallback,omitempty"`
	Injury      *InjuryEvidence `json:"injury,omitempty"`
}

// InjuryEvidence stores counts, not reported conditions, weekly records, an
// employment denominator, or a probability. Nil indicates no report input.
type InjuryEvidence struct {
	StatRows  int            `json:"stat_rows"`
	Reports   int            `json:"reports,omitempty"`
	Conflicts int            `json:"conflicts,omitempty"`
	Statuses  map[string]int `json:"statuses,omitempty"`
}

type GameGap struct {
	GameID    string
	Franchise string
	Position  string
	Reason    string
	PlayerID  string `json:",omitempty"`
}

type DepthGap struct {
	Franchise, Position  string
	Candidates, Required int
}

type SeasonAudit struct {
	Season, Games, Teams                                          int
	Scored                                                        map[string]int
	Candidates, Fallbacks                                         map[string]int
	KickerRows, DefenseBoxes, VerifiedPBP                         int
	InjuryInput                                                   bool
	InjuryReports, InjuryConflicts, InjuryTeams, CandidateReports int
	NoComparison                                                  []string
	GameGaps                                                      []GameGap
	DepthGaps                                                     []DepthGap
}

type inputs struct{ player, team, pbp, injury io.Reader }
type builder struct {
	schedule   *nfldata.Schedule
	candidates []scoring.Candidate
	details    map[nfldata.StintKey]Candidate
	teams      []Team
	audits     []SeasonAudit
}

func (b *builder) addSeason(year int, in inputs) error {
	s, games := b.schedule.Season(year)
	if len(games) == 0 {
		return fmt.Errorf("no completed regular-season games")
	}
	// Player readers use different required projections; replay only this asset.
	player, err := io.ReadAll(in.player)
	if err != nil {
		return fmt.Errorf("player: %w", err)
	}
	offense, err := s.ReadOffense(bytes.NewReader(player))
	if err != nil {
		return fmt.Errorf("offense: %w", err)
	}
	kickers, err := s.ReadKickers(bytes.NewReader(player))
	if err != nil {
		return fmt.Errorf("kickers: %w", err)
	}
	defense, err := s.ReadDefense(in.team, in.pbp)
	if err != nil {
		return fmt.Errorf("defense: %w", err)
	}
	var reports nfldata.InjuryReports
	if in.injury != nil {
		reports, err = s.ReadInjuryReports(in.injury)
		if err != nil {
			return fmt.Errorf("injuries: %w", err)
		}
	}
	a := SeasonAudit{Season: year, Games: len(games) / 2, InjuryInput: in.injury != nil, Scored: map[string]int{}, Candidates: map[string]int{}, Fallbacks: map[string]int{}}
	a.InjuryReports, a.InjuryConflicts, a.InjuryTeams = reports.Coverage()
	for _, role := range roles {
		a.Scored[role] = 0
		a.Candidates[role] = 0
		a.Fallbacks[role] = 0
	}
	type coverageKey struct {
		game nfldata.GameTeamKey
		role string
	}
	covered := map[coverageKey]bool{}
	if b.details == nil {
		b.details = map[nfldata.StintKey]Candidate{}
	}
	mark := func(g nfldata.TeamGame, role string) {
		covered[coverageKey{nfldata.GameTeamKey{GameID: g.GameID, Franchise: g.Team.Franchise}, role}] = true
		a.Scored[role]++
	}
	add := func(k nfldata.StintKey, name, role string, points []scoring.Points, ids []string) {
		summary, ok := scoring.Summarize(points)
		if !ok {
			return
		}
		detail := Candidate{ID: k.PlayerID, Name: name, Games: summary.Games, Average: summary.Average, Floor: summary.Floor, Ceiling: summary.Ceiling}
		if in.injury != nil && role != "D/ST" {
			e := &InjuryEvidence{StatRows: len(ids)}
			for _, g := range s.AvailabilityEvidence(k, ids, reports) {
				if !g.Reported {
					continue
				}
				e.Reports++
				if g.ReportConflict {
					e.Conflicts++
				} else if g.ReportStatus != "" {
					if e.Statuses == nil {
						e.Statuses = map[string]int{}
					}
					e.Statuses[g.ReportStatus]++
				}
			}
			a.CandidateReports += e.Reports
			detail.Injury = e
		}
		b.details[k] = detail
		b.candidates = append(b.candidates, scoring.Candidate{Season: k.Season, Franchise: k.Franchise, Position: role, ID: k.PlayerID, Summary: summary})
	}
	for k, lines := range offense {
		first := lines[0]
		var points []scoring.Points
		var ids []string
		for _, g := range lines {
			if g.Position != first.Position {
				return fmt.Errorf("%+v changes position from %s to %s", k, first.Position, g.Position)
			}
			points = append(points, scoring.Offense(g))
			ids = append(ids, g.GameID)
			mark(g.TeamGame, g.Position)
		}
		add(k, first.Name, first.Position, points, ids)
	}
	for k, lines := range kickers {
		var points []scoring.Points
		var ids []string
		for _, g := range lines {
			a.KickerRows++
			ids = append(ids, g.GameID)
			if p, ok := scoring.Kicker(g); ok {
				points = append(points, p)
				mark(g.TeamGame, "K")
			} else {
				a.GameGaps = append(a.GameGaps, GameGap{g.GameID, k.Franchise, "K", "missing_made_distance", k.PlayerID})
			}
		}
		add(k, lines[0].Name, "K", points, ids)
	}
	var franchise string
	var defenseScores []scoring.Points
	flush := func() {
		if franchise == "" {
			return
		}
		identity, _ := nfldata.ResolveTeam(year, franchise)
		add(nfldata.StintKey{PlayerID: "D/ST:" + franchise, Season: year, Franchise: franchise}, identity.Name+" D/ST", "D/ST", defenseScores, nil)
		defenseScores = nil
	}
	for _, g := range games {
		f := g.Team.Franchise
		if f != franchise {
			flush()
			franchise = f
			a.Teams++
			b.teams = append(b.teams, Team{year, f, g.Team.Name, map[string][]Candidate{}})
		}
		k := nfldata.GameTeamKey{GameID: g.GameID, Franchise: f}
		d := defense[k]
		if d.Box != nil {
			a.DefenseBoxes++
		} else {
			a.GameGaps = append(a.GameGaps, GameGap{g.GameID, f, "D/ST", "missing_box", ""})
		}
		if d.Touchdowns != nil {
			a.VerifiedPBP++
		} else {
			a.GameGaps = append(a.GameGaps, GameGap{g.GameID, f, "D/ST", "unverified_pbp", ""})
		}
		if p, ok := scoring.Defense(d); ok {
			defenseScores = append(defenseScores, p)
			mark(g, "D/ST")
		}
		for _, role := range roles[:5] {
			if !covered[coverageKey{k, role}] {
				a.GameGaps = append(a.GameGaps, GameGap{g.GameID, f, role, "no_scored_line", ""})
			}
		}
	}
	flush()
	slices.SortFunc(a.GameGaps, func(a, b GameGap) int {
		return cmp.Or(cmp.Compare(a.GameID, b.GameID), cmp.Compare(a.Franchise, b.Franchise), cmp.Compare(a.Position, b.Position), cmp.Compare(a.Reason, b.Reason), cmp.Compare(a.PlayerID, b.PlayerID))
	})
	b.audits = append(b.audits, a)
	return nil
}

func (b *builder) finish() (Catalog, []SeasonAudit, error) {
	ranking, err := scoring.RankCandidates(b.candidates)
	if err != nil {
		return Catalog{}, nil, err
	}
	audits := map[int]*SeasonAudit{}
	for i := range b.audits {
		a := &b.audits[i]
		audits[a.Season] = a
	}
	qualified := map[scoring.SeasonRole]bool{}
	for _, c := range b.candidates {
		if c.Games >= 3 {
			qualified[scoring.SeasonRole{Season: c.Season, Position: c.Position}] = true
		}
	}
	for _, a := range audits {
		for _, role := range roles {
			if !qualified[scoring.SeasonRole{Season: a.Season, Position: role}] {
				a.NoComparison = append(a.NoComparison, role)
			}
		}
	}
	for _, team := range b.teams {
		a := audits[team.Season]
		for _, role := range roles {
			for _, c := range ranking.ByTeam[scoring.TeamRole{Season: team.Season, Franchise: team.Franchise, Position: role}] {
				entry := b.details[nfldata.StintKey{PlayerID: c.ID, Season: c.Season, Franchise: c.Franchise}]
				if c.OverallRank != 0 {
					rating := c.Rating
					entry.Rating = &rating
				}
				entry.OverallRank = c.OverallRank
				entry.Fallback = c.Fallback
				team.Roles[role] = append(team.Roles[role], entry)
				a.Candidates[role]++
				if c.Fallback {
					a.Fallbacks[role]++
				}
			}
			needed := 1
			if role == "WR" {
				needed = 2
			}
			if n := len(team.Roles[role]); n < needed {
				a.DepthGaps = append(a.DepthGaps, DepthGap{team.Franchise, role, n, needed})
			}
		}
	}
	return Catalog{Version: schemaVersion, Teams: b.teams}, b.audits, nil
}
