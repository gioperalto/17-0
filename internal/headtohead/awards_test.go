package headtohead

import (
	"slices"
	"testing"
)

func TestRankedEventAwardThresholds(t *testing.T) {
	for _, tc := range []struct {
		name                            string
		before, after, opponent, streak int
		won                             bool
		want                            []string
	}{
		{"below Pro", 1480, 1499, 1499, 1, true, nil},
		{"into Pro", 1499, 1500, 1500, 1, true, []string{"h2h-pro", "h2h-upset"}},
		{"already Pro", 1500, 1516, 1500, 1, true, nil},
		{"through Pro", 1499, 2100, 1499, 1, true, []string{"h2h-pro", "h2h-elite"}},
		{"below Elite", 2083, 2099, 2083, 1, true, nil},
		{"into Elite", 2099, 2100, 2099, 1, true, []string{"h2h-elite"}},
		{"already Elite", 2100, 2116, 2100, 1, true, nil},
		{"small rating edge but same league", 1000, 1020, 1199, 1, true, nil},
		{"two leagues based on pre-match", 1499, 1526, 1800, 1, true, []string{"h2h-pro", "h2h-upset", "h2h-giant"}},
		{"higher league loss", 1499, 1490, 2100, 1, false, nil},
		{"nine wins", 1050, 1066, 1050, 9, true, nil},
		{"ten wins", 1050, 1066, 1050, 10, true, []string{"h2h-ten"}},
		{"four losses", 1050, 1034, 1050, 4, false, nil},
		{"five losses", 1050, 1034, 1050, 5, false, []string{"h2h-five"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := eventAwardKeys(tc.before, tc.after, tc.opponent, tc.won, tc.streak)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
