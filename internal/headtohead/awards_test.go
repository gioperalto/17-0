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
		{"below Pro", 1180, 1199, 1199, 1, true, nil},
		{"into Pro", 1199, 1200, 1200, 1, true, []string{"h2h-pro", "h2h-upset"}},
		{"already Pro", 1500, 1516, 1500, 1, true, nil},
		{"through Pro", 1199, 2000, 1199, 1, true, []string{"h2h-pro", "h2h-elite"}},
		{"below Elite", 1983, 1999, 1983, 1, true, nil},
		{"into Elite", 1999, 2000, 1999, 1, true, []string{"h2h-elite"}},
		{"already Elite", 2000, 2016, 2000, 1, true, nil},
		{"small rating edge but same league", 1000, 1020, 1199, 1, true, nil},
		{"two leagues based on pre-match", 1199, 1226, 1600, 1, true, []string{"h2h-pro", "h2h-upset", "h2h-giant"}},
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
