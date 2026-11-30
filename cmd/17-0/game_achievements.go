package main

import (
	"net/http"
	"slices"

	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/headtohead"
	"github.com/gioperalto/17-0/internal/simulation"
)

type achievement struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Criteria string `json:"criteria"`
	Mark     string `json:"mark"`
	Theme    string `json:"theme,omitempty"`
	URL      string `json:"url,omitempty"`
}

var soloAchievementCatalog = [...]achievement{
	{ID: "perfect", Name: "The Perfect Script", Criteria: "Finish a season 17–0.", Mark: "17–0", Theme: "dynasty"},
	{ID: "sixteen", Name: "One More Sunday", Criteria: "Go 16–0 through the first 16 games.", Mark: "16–0"},
	{ID: "injured", Name: "Full Waiting Room", Criteria: "Have at least three different drafted players miss a game due to injury in one season.", Mark: "IR"},
	{ID: "homecoming", Name: "Homecoming", Criteria: "Complete a draft with a QB from the exact franchise and year you are running.", Mark: "QB"},
	{ID: "winless", Name: "The Reverse Sweep", Criteria: "Finish a season 0–17.", Mark: "0–17", Theme: "reverse"},
	{ID: "elite", Name: "All-Pro Assembly", Criteria: "Complete a draft with ratings of 95 or higher in all seven slots.", Mark: "95+", Theme: "emerald"},
	{ID: "hospital", Name: "Walking Wounded", Criteria: "Complete a Standard draft with high injury risk in all six modeled slots (excludes D/ST).", Mark: "HIGH", Theme: "triage"},
	{ID: "first", Name: "On the Board", Criteria: "Finish a season.", Mark: "17"},
	{ID: "pro", Name: "No Cheat Sheet", Criteria: "Finish a season in Pro mode.", Mark: "PRO"},
	{ID: "streak", Name: "Heater", Criteria: "Win at least five games in a row in one season.", Mark: "5W"},
	{ID: "road", Name: "Road Warriors", Criteria: "Win all eight away games in one season.", Mark: "8W"},
	{ID: "clean", Name: "Clean Bill", Criteria: "Finish a season without any players missing a game due to injury.", Mark: "0 IR"},
}

var rankedAchievementCatalog = [...]achievement{
	{ID: headtohead.AwardPro, Name: "Called Up", Criteria: "Advance to Pro League from below it in Pro Arena.", Mark: "PRO"},
	{ID: headtohead.AwardElite, Name: "Gold Jacket", Criteria: "Advance to Elite League in Pro Arena.", Mark: "ELITE"},
	{ID: headtohead.AwardTen, Name: "Ten Straight", Criteria: "Win 10 consecutive Pro Arena games.", Mark: "10W"},
	{ID: headtohead.AwardFive, Name: "Rebuild Year", Criteria: "Lose 5 consecutive Pro Arena games.", Mark: "5L"},
	{ID: headtohead.AwardUpset, Name: "Any Given Sunday", Criteria: "Win a Pro Arena game against an opponent at least one league above you.", Mark: "+1"},
	{ID: headtohead.AwardGiant, Name: "Giant Slayer", Criteria: "Win a Pro Arena game against an opponent at least two leagues above you.", Mark: "+2"},
	{ID: headtohead.AwardFirst, Name: "King of the Hill", Criteria: "Reach #1 on the Pro Arena leaderboard after playing a match.", Mark: "#1"},
	{ID: headtohead.AwardTopTen, Name: "Playoff Picture", Criteria: "Reach the Pro Arena leaderboard top 10 after playing a match.", Mark: "TOP 10"},
}

var quickPlayAchievement = achievement{ID: headtohead.AwardQuickPlayFirst, Name: "Quick Play Royalty", Criteria: "Reach #1 on the Quick Play leaderboard after completing a match.", Mark: "QP"}

var achievementCatalog = slices.Concat(soloAchievementCatalog[:], rankedAchievementCatalog[:], []achievement{quickPlayAchievement})

func earnedAchievements(earned map[string]bool) []achievement {
	var awards []achievement
	for _, a := range soloAchievementCatalog {
		if earned[a.ID] {
			awards = append(awards, a)
		}
	}
	return awards
}

func rosterAchievements(s gameState, roster []gameSlot) []achievement {
	if !s.State.Complete() || len(roster) != len(gameSlots) {
		return nil
	}
	elite, hospital := true, s.Mode == "standard"
	for _, slot := range roster {
		if slot.Pick == nil {
			return nil
		}
		p := slot.Pick.Player
		elite = elite && p.Rating != nil && *p.Rating >= simulation.EliteRating && *p.Rating <= 100
		if slot.Slot != "D/ST" {
			hospital = hospital && p.InjuryRisk == "high"
		}
	}
	return earnedAchievements(map[string]bool{
		"homecoming": s.State.Roster[draft.QB].Draw == s.State.Franchise,
		"elite":      elite, "hospital": hospital,
	})
}

// Called only for a successful simulation. Neutral games are not away games.
func seasonAchievements(mode string, season simulation.Season) []achievement {
	var streak, away, awayWins int
	var heater bool
	injured := make(map[string]struct{})
	for _, game := range season.Games {
		if game.Won {
			streak++
		} else {
			streak = 0
		}
		heater = heater || streak >= 5
		if game.Venue == "away" {
			away++
			if game.Won {
				awayWins++
			}
		}
		for _, id := range game.Absent {
			injured[id] = struct{}{}
		}
	}
	return earnedAchievements(map[string]bool{
		"perfect": season.Wins == simulation.Games,
		"sixteen": season.FirstLoss == 0 || season.FirstLoss == simulation.Games,
		"injured": len(injured) >= 3,
		"winless": season.Wins == 0,
		"first":   true,
		"pro":     mode == "pro",
		"streak":  heater,
		"road":    away == 8 && awayWins == 8,
		"clean":   len(injured) == 0,
	})
}

func registerAchievements(mux *http.ServeMux, origin string, key shareKey) {
	mux.HandleFunc("GET /api/achievements", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			return
		}
		writeGameJSON(w, http.StatusOK, achievementCatalog)
	})
	registerAchievementShare(mux, origin, key)
}
