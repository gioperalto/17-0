package catalog

import "github.com/gioperalto/17-0/internal/nfldata"

// LeadershipSummary is a season-level projection, without individual game
// rows. Empty names mark stints for which the role was not verified.
type LeadershipSummary struct {
	Owners    []LeadershipStint `json:"owners"`
	Personnel []LeadershipStint `json:"personnel"`
	Coaches   []LeadershipStint `json:"coaches"`
}

type LeadershipStint struct {
	Name      string `json:"name,omitempty"`
	Title     string `json:"title,omitempty"`
	Source    string `json:"source,omitempty"`
	Interim   bool   `json:"interim,omitempty"`
	FirstWeek int    `json:"first_week"`
	LastWeek  int    `json:"last_week"`
	Games     int    `json:"games"`
}

// SummarizeLeadership compresses the offline, week-ordered leadership join.
// Byes are not games, and an unverified game breaks an otherwise known stint.
// For head coaches, Source is the independent interim evidence when available;
// regular coaching names already have the documented schedule as their source.
func SummarizeLeadership(franchise nfldata.FranchiseLeadership) LeadershipSummary {
	var summary LeadershipSummary
	for _, game := range franchise.Played {
		appendStint(&summary.Owners, game.Week, game.Owner.Leader, false)
		appendStint(&summary.Personnel, game.Week, game.Personnel.Leader, false)
		appendStint(&summary.Coaches, game.Week, nfldata.Leader{Name: game.Coach, Source: game.InterimSource}, game.InterimSource != "")
	}
	return summary
}

func appendStint(stints *[]LeadershipStint, week int, leader nfldata.Leader, interim bool) {
	if n := len(*stints); n > 0 {
		last := &(*stints)[n-1]
		if last.Name == leader.Name && last.Title == leader.Title && last.Source == leader.Source && last.Interim == interim {
			last.LastWeek = week
			last.Games++
			return
		}
	}
	*stints = append(*stints, LeadershipStint{
		Name: leader.Name, Title: leader.Title, Source: leader.Source, Interim: interim,
		FirstWeek: week, LastWeek: week, Games: 1,
	})
}
