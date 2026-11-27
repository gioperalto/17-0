package nfldata

import (
	_ "embed"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

const coachScheduleSource = "https://github.com/nflverse/nflverse-data/releases/download/schedules/games.csv"

//go:embed data/leadership.csv
var curatedLeadership string

//go:embed data/leadership_personnel.csv
var curatedPersonnel string

// ReadHistoricalLeadership uses the checked-in, intentionally partial evidence.
func ReadHistoricalLeadership(games io.Reader) (*LeadershipIndex, error) {
	return readLeadership(games, strings.NewReader(curatedLeadership), strings.NewReader(curatedPersonnel))
}

// Leader retains the documented title rather than assigning an official GM
// title to an equivalent personnel lead. A zero Leader means unavailable.
type Leader struct{ Name, Title, Source string }

type CoachStint struct {
	Name                       string
	Games, FirstWeek, LastWeek int
	Source                     string
	// Nonempty only when the interim appointment has independent evidence.
	InterimSource string
}

// LeadershipGame preserves the evidence needed to group games by who actually
// coached under each owner; it is not a rating or a claim of causation.
type LeadershipGame struct {
	TeamGame
	Date                 time.Time
	Coach, ScheduleCoach string
	InterimSource        string
	Owner, Personnel     LeadTerm
}

type FranchiseLeadership struct {
	Team              TeamIdentity
	Season, Games     int
	Coaches           []CoachStint
	Owners, Personnel []LeadTerm
	Played            []LeadershipGame
}

type LeadershipIndex struct {
	teams map[teamSeason]FranchiseLeadership
}

// ReadLeadership joins coach names from completed regular-season game sides to
// separately sourced owner, football personnel and interim-coach evidence.
// Dated interim appointments take precedence over the raw schedule coach.
func ReadLeadership(games, evidence io.Reader) (*LeadershipIndex, error) {
	return readLeadership(games, evidence)
}

func readLeadership(games io.Reader, evidence ...io.Reader) (*LeadershipIndex, error) {
	rows, err := readTable(games, scheduleColumns+" gameday away_coach home_coach")
	if err != nil {
		return nil, fmt.Errorf("leadership schedule: %w", err)
	}
	schedule, err := scheduleFromRows(rows)
	if err != nil {
		return nil, fmt.Errorf("leadership schedule: %w", err)
	}
	terms, err := readLeadTerms(evidence...)
	if err != nil {
		return nil, fmt.Errorf("leadership evidence: %w", err)
	}
	type gameSource struct {
		date    time.Time
		coaches map[string]string
	}
	sources := make(map[string]gameSource)
	for _, r := range rows {
		if r["game_type"] != "REG" || missing(r["away_score"]) || missing(r["home_score"]) {
			continue
		}
		year, _ := nonnegative(r, "season") // Already validated by scheduleFromRows.
		if year < 2002 || year > 2025 {
			continue
		}
		date, err := time.Parse(time.DateOnly, r["gameday"])
		if err != nil || (date.Year() != year && date.Year() != year+1) {
			return nil, fmt.Errorf("game %q: invalid date %q", r["game_id"], r["gameday"])
		}
		g := gameSource{date: date, coaches: map[string]string{}}
		for _, side := range []string{"away", "home"} {
			team, _ := ResolveTeam(year, r[side+"_team"])
			name := strings.TrimSpace(r[side+"_coach"])
			if !missing(name) {
				g.coaches[team.Franchise] = name
			}
		}
		sources[r["game_id"]] = g
	}
	idx := &LeadershipIndex{teams: make(map[teamSeason]FranchiseLeadership)}
	for key, played := range schedule.byTeam {
		if key.season < 2002 || key.season > 2025 {
			continue
		}
		team := FranchiseLeadership{Team: played[0].Team, Season: key.season, Games: len(played)}
		for _, g := range played {
			src := sources[g.GameID]
			raw := src.coaches[key.team]
			e := LeadershipGame{TeamGame: g, Date: src.date, Coach: raw, ScheduleCoach: raw}
			for _, term := range terms[key.team] {
				if !term.covers(key.season, src.date) {
					continue
				}
				switch term.Role {
				case "owner":
					e.Owner = term
				case "personnel":
					e.Personnel = term
				case "interim_coach":
					e.Coach, e.InterimSource = term.Name, term.Source
				}
			}
			name, interim := e.Coach, e.InterimSource
			team.Played = append(team.Played, e)
			if e.Owner.Name != "" && !slices.Contains(team.Owners, e.Owner) {
				team.Owners = append(team.Owners, e.Owner)
			}
			if e.Personnel.Name != "" && !slices.Contains(team.Personnel, e.Personnel) {
				team.Personnel = append(team.Personnel, e.Personnel)
			}
			n := len(team.Coaches)
			if n > 0 && team.Coaches[n-1].Name == name && team.Coaches[n-1].InterimSource == interim {
				team.Coaches[n-1].Games++
				team.Coaches[n-1].LastWeek = g.Week
			} else {
				source := coachScheduleSource
				if interim != "" {
					source = interim
				} else if name == "" {
					source = ""
				}
				team.Coaches = append(team.Coaches, CoachStint{Name: name, Games: 1, FirstWeek: g.Week, LastWeek: g.Week, Source: source, InterimSource: interim})
			}
		}
		idx.teams[key] = team
	}
	return idx, nil
}

// Lookup accepts the same aliases as ResolveTeam and returns a defensive copy.
func (i *LeadershipIndex) Lookup(season int, code string) (FranchiseLeadership, bool) {
	id, err := ResolveTeam(season, code)
	if err != nil {
		return FranchiseLeadership{}, false
	}
	t, ok := i.teams[teamSeason{season, id.Franchise}]
	t.Coaches = slices.Clone(t.Coaches)
	t.Owners = slices.Clone(t.Owners)
	t.Personnel = slices.Clone(t.Personnel)
	t.Played = slices.Clone(t.Played)
	return t, ok
}
