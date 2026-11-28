package main

import "github.com/gioperalto/17-0/internal/catalog"

type staffingNote struct {
	FirstWeek int    `json:"first_week"`
	LastWeek  int    `json:"last_week"`
	Games     int    `json:"games"`
	Label     string `json:"label"`
	Detail    string `json:"detail"`
	Source    string `json:"source"`
}

type gameLeadership struct {
	catalog.LeadershipSummary
	PersonnelNotes []staffingNote `json:"personnel_notes,omitempty"`
}

// These accounts describe shared duties or transitions, not individual appointments. Keep
// them separate from named coverage and apply only to the audited stint.
var documentedStaffing = map[catalog.TeamKey]staffingNote{
	{Franchise: "ATL", Season: 2003}: {15, 15, 1, "Front-office transition", "Dan Reeves had been dismissed. Rich McKay joined the day after this game; Wade Phillips was interim head coach.", "https://www.orlandosentinel.com/2003/12/15/a-win-and-a-loss-3"},
	{Franchise: "CLE", Season: 2004}: {13, 17, 5, "Front-office transition", "The Browns began reorganizing after Butch Davis resigned. Terry Robiskie took over as head coach; Phil Savage was hired as GM after the season.", "https://www.news-herald.com/2004/12/01/super-quest-beginsagain"},
	{Franchise: "CLE", Season: 2009}: {10, 17, 8, "Front-office transition", "George Kokinis left in November. Eric Mangini remained head coach, and Tom Heckert was hired as GM after the season.", "https://www.nfl.com/news/browns-coach-mangini-remains-quiet-about-kokinis-departure-09000d5d813ec489"},
	{Franchise: "CAR", Season: 2020}: {16, 17, 2, "GM search underway", "Carolina began its search after Marty Hurney’s December 21 departure. The club reached an agreement with Scott Fitterer after the season.", "https://www.panthers.com/news/panthers-part-ways-marty-hurney-general-manager"},
	{Franchise: "LV", Season: 2011}:  {5, 17, 12, "Shared personnel duties", "Mark Davis, head coach Hue Jackson, and other Raiders staff shared decisions after Al Davis died.", "https://www.raiders.com/news/coach-jackson-monday-6033257"},
	{Franchise: "NO", Season: 2012}:  {1, 9, 8, "Shared personnel duties", "Ryan Pace, Rick Reiprish, and Khai Harley covered duties during Mickey Loomis’s suspension.", "https://www.si.com/more-sports/2012/08/17/mickey-loomis"},
	{Franchise: "PHI", Season: 2015}: {17, 17, 1, "Shared personnel duties", "Tom Donahoe managed the personnel department day to day; Howie Roseman oversaw its staff after Chip Kelly’s dismissal.", "https://www.philadelphiaeagles.com/news/who-will-be-the-eagles-next-head-coach-16609057"},
	{Franchise: "ATL", Season: 2020}: {6, 17, 11, "Shared personnel duties", "The existing football operations staff took on GM duties under team president Rich McKay’s oversight.", "https://www.atlantafalcons.com/news/atlanta-falcons-gm-thomas-dimitroff-coach-dan-quinn-relieved-of-their-duties"},
	{Franchise: "DET", Season: 2020}: {13, 17, 5, "Shared personnel duties", "A five-person front-office group shared roster decisions with interim coach Darrell Bevell.", "https://www.detroitlions.com/news/key-questions-what-changes-did-defense-make-in-second-half-vs-bears"},
}

func leadershipView(key catalog.TeamKey, summary catalog.LeadershipSummary) *gameLeadership {
	v := &gameLeadership{LeadershipSummary: summary}
	note, ok := documentedStaffing[key]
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
