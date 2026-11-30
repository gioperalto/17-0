package main

import "github.com/gioperalto/17-0/internal/simulation"

func seasonRecap(grade string, season simulation.Season, names map[string]string) string {
	var opening string
	switch grade {
	case "S+":
		opening = "Your team did what the ’72 Dolphins made famous, with a 17-game schedule to get through. Every week, somebody got a shot at spoiling perfection. Nobody did."
	case "S":
		opening = "One Sunday stood between your team and perfection. The rest of the league had seventeen chances to beat you, and only one opponent managed it."
	case "A":
		opening = "Nobody wanted to see this team on the schedule. Perfection was off the table, but there were plenty of Sundays worth remembering."
	case "B":
		opening = "This team gave its fans more good Sundays than bad ones. There’s enough here to build on, and a few games you’ll want another crack at."
	case "C":
		opening = "Some weeks it looked like you’d cracked the draft. Other weeks you were back at the drawing board. There was never much time to get comfortable either way."
	case "D":
		opening = "A few Sundays made the whole draft look like a good idea. There just weren’t enough of them."
	case "F":
		opening = "The best thing about the offseason? Nobody can hand you another loss. Time to look at that draft board with fresh eyes."
	}
	record := simulation.Recap(season, names)
	if opening == "" {
		return record
	}
	return opening + "\n\n" + record
}
