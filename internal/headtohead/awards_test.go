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
		{"below Pro", 980, 999, 999, 1, true, nil},
		{"back into starting tier", 999, 1000, 1000, 1, true, []string{"h2h-pro", "h2h-upset"}},
		{"already Pro", 1000, 1016, 1000, 1, true, nil},
		{"through Pro", 999, 1400, 999, 1, true, []string{"h2h-pro", "h2h-elite"}},
		{"below Elite", 1383, 1399, 1383, 1, true, nil},
		{"into Elite", 1399, 1400, 1399, 1, true, []string{"h2h-elite"}},
		{"already Elite", 1400, 1416, 1400, 1, true, nil},
		{"small rating edge but same league", 1000, 1020, 1199, 1, true, nil},
		{"two leagues based on pre-match", 999, 1026, 1200, 1, true, []string{"h2h-pro", "h2h-upset", "h2h-giant"}},
		{"higher league loss", 999, 990, 1400, 1, false, nil},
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
