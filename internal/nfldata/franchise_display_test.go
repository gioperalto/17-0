package nfldata

import "testing"

func TestFranchiseDisplayNames(t *testing.T) {
	// Current teams as listed in the NFL directory, independent of historical names.
	want := map[string]string{
		"ARI": "Arizona Cardinals",
		"ATL": "Atlanta Falcons",
		"BAL": "Baltimore Ravens",
		"BUF": "Buffalo Bills",
		"CAR": "Carolina Panthers",
		"CHI": "Chicago Bears",
		"CIN": "Cincinnati Bengals",
		"CLE": "Cleveland Browns",
		"DAL": "Dallas Cowboys",
		"DEN": "Denver Broncos",
		"DET": "Detroit Lions",
		"GB":  "Green Bay Packers",
		"HOU": "Houston Texans",
		"IND": "Indianapolis Colts",
		"JAX": "Jacksonville Jaguars",
		"KC":  "Kansas City Chiefs",
		"LA":  "Los Angeles Rams",
		"LAC": "Los Angeles Chargers",
		"LV":  "Las Vegas Raiders",
		"MIA": "Miami Dolphins",
		"MIN": "Minnesota Vikings",
		"NE":  "New England Patriots",
		"NO":  "New Orleans Saints",
		"NYG": "New York Giants",
		"NYJ": "New York Jets",
		"PHI": "Philadelphia Eagles",
		"PIT": "Pittsburgh Steelers",
		"SEA": "Seattle Seahawks",
		"SF":  "San Francisco 49ers",
		"TB":  "Tampa Bay Buccaneers",
		"TEN": "Tennessee Titans",
		"WAS": "Washington Commanders",
	}
	for code, name := range want {
		if got := FranchiseDisplayName(code); got != name {
			t.Errorf("%s: got %q, want %q", code, got, name)
		}
	}
}

func TestFranchiseDisplayNameAliases(t *testing.T) {
	for alias, code := range map[string]string{
		"STL": "LA", "LAR": "LA", " OaK ": "LV", "SD": "LAC", "SDG": "LAC",
		"WSH": "WAS", "WFT": "WAS", "JAC": "JAX",
	} {
		if got, want := FranchiseDisplayName(alias), FranchiseDisplayName(code); got != want {
			t.Errorf("%s: got %q, want %q", alias, got, want)
		}
	}
	for _, code := range []string{"", " unk "} {
		if got := FranchiseDisplayName(code); got != code {
			t.Errorf("unknown code %q changed to %q", code, got)
		}
	}
}
