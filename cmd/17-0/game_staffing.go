package main

import "github.com/gioperalto/17-0/internal/catalog"

type staffingNote struct {
	FirstWeek int    `json:"first_week"`
	LastWeek  int    `json:"last_week"`
	Games     int    `json:"games"`
	Detail    string `json:"detail"`
	Source    string `json:"source"`
}

type gameLeadership struct {
	catalog.LeadershipSummary
	PersonnelNotes []staffingNote `json:"personnel_notes,omitempty"`
}

// These accounts describe shared duties, not individual appointments. Keep
// them separate from named coverage and apply only to the audited stint.
var sharedStaffing = map[catalog.TeamKey]staffingNote{
	{Franchise: "LV", Season: 2011}:  {5, 17, 12, "Mark Davis, head coach Hue Jackson, and other Raiders staff shared decisions after Al Davis died.", "https://www.raiders.com/news/coach-jackson-monday-6033257"},
	{Franchise: "NO", Season: 2012}:  {1, 9, 8, "Ryan Pace, Rick Reiprish, and Khai Harley covered duties during Mickey Loomis’s suspension.", "https://www.si.com/more-sports/2012/08/17/mickey-loomis"},
	{Franchise: "PHI", Season: 2015}: {17, 17, 1, "Tom Donahoe managed the personnel department day to day; Howie Roseman oversaw its staff after Chip Kelly’s dismissal.", "https://www.philadelphiaeagles.com/news/who-will-be-the-eagles-next-head-coach-16609057"},
	{Franchise: "ATL", Season: 2020}: {6, 17, 11, "The existing football operations staff took on GM duties under team president Rich McKay’s oversight.", "https://www.atlantafalcons.com/news/atlanta-falcons-gm-thomas-dimitroff-coach-dan-quinn-relieved-of-their-duties"},
	{Franchise: "DET", Season: 2020}: {13, 17, 5, "A five-person front-office group shared roster decisions with interim coach Darrell Bevell.", "https://www.detroitlions.com/news/key-questions-what-changes-did-defense-make-in-second-half-vs-bears"},
}

func leadershipView(key catalog.TeamKey, summary catalog.LeadershipSummary) *gameLeadership {
	v := &gameLeadership{LeadershipSummary: summary}
	note, ok := sharedStaffing[key]
	if ok {
		for _, stint := range summary.Personnel {
			if stint.Name == "" && stint.FirstWeek == note.FirstWeek && stint.LastWeek == note.LastWeek && stint.Games == note.Games {
				v.PersonnelNotes = []staffingNote{note}
				break
			}
		}
	}
	return v
}
