package nfldata

import (
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const leadTermColumns = "franchise role name title first_season last_season from until source"

// LeadTerm describes one sourced appointment. The season bounds are inclusive;
// optional From and Until dates are inclusive and exclusive respectively.
// Zero dates represent season-level precision, not inferred transaction dates.
type LeadTerm struct {
	Leader
	Role                    string
	FirstSeason, LastSeason int
	From, Until             time.Time
}

func (t LeadTerm) covers(season int, date time.Time) bool {
	return season >= t.FirstSeason && season <= t.LastSeason &&
		(t.From.IsZero() || !date.Before(t.From)) && (t.Until.IsZero() || date.Before(t.Until))
}

func (t LeadTerm) overlaps(o LeadTerm) bool {
	return t.Role == o.Role && t.FirstSeason <= o.LastSeason && o.FirstSeason <= t.LastSeason &&
		(t.Until.IsZero() || o.From.IsZero() || o.From.Before(t.Until)) &&
		(o.Until.IsZero() || t.From.IsZero() || t.From.Before(o.Until))
}

func readLeadTerms(evidence ...io.Reader) (map[string][]LeadTerm, error) {
	var rows []row
	for i, r := range evidence {
		batch, err := readTable(r, leadTermColumns)
		if err != nil {
			return nil, fmt.Errorf("evidence table %d: %w", i+1, err)
		}
		rows = append(rows, batch...)
	}
	out := make(map[string][]LeadTerm)
	for i, r := range rows {
		t, team, err := parseLeadTerm(r)
		if err != nil {
			return nil, fmt.Errorf("record %d: %w", i+1, err)
		}
		for _, o := range out[team] {
			if t.overlaps(o) {
				return nil, fmt.Errorf("record %d: overlapping %s appointments for %s (%s and %s)", i+1, t.Role, team, o.Name, t.Name)
			}
		}
		out[team] = append(out[team], t)
	}
	return out, nil
}

func parseLeadTerm(r row) (LeadTerm, string, error) {
	for k, v := range r {
		r[k] = strings.TrimSpace(v)
	}
	first, e1 := strconv.Atoi(r["first_season"])
	last, e2 := strconv.Atoi(r["last_season"])
	if e1 != nil || e2 != nil || first < 2002 || last > 2025 || first > last {
		return LeadTerm{}, "", fmt.Errorf("invalid season bounds %q–%q", r["first_season"], r["last_season"])
	}
	team, err := ResolveTeam(first, r["franchise"])
	if err != nil {
		return LeadTerm{}, "", err
	}
	role := r["role"]
	switch role {
	case "owner", "personnel", "interim_coach":
	default:
		return LeadTerm{}, "", fmt.Errorf("invalid role %q", role)
	}
	name, title, source := r["name"], r["title"], r["source"]
	u, err := url.Parse(source)
	if missing(name) || missing(title) || err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return LeadTerm{}, "", fmt.Errorf("expected name, actual title and HTTPS source")
	}
	t := LeadTerm{Leader: Leader{name, title, source}, Role: role, FirstSeason: first, LastSeason: last}
	for _, b := range []struct {
		column string
		dest   *time.Time
		season int
	}{{"from", &t.From, first}, {"until", &t.Until, last}} {
		if r[b.column] == "" {
			continue
		}
		date, err := time.Parse(time.DateOnly, r[b.column])
		if err != nil || (date.Year() != b.season && (date.Year() != b.season+1 || date.Month() > time.February)) {
			return LeadTerm{}, "", fmt.Errorf("invalid %s date %q for season %d", b.column, r[b.column], b.season)
		}
		*b.dest = date
	}
	if !t.From.IsZero() && !t.Until.IsZero() && !t.From.Before(t.Until) {
		return LeadTerm{}, "", fmt.Errorf("from must precede until")
	}
	if role == "interim_coach" && t.From.IsZero() {
		return LeadTerm{}, "", fmt.Errorf("interim coach evidence requires an effective date")
	}
	return t, team.Franchise, nil
}
