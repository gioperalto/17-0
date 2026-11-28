package simulation

import "testing"

func TestFieldLogOdds(t *testing.T) {
	for _, tc := range []struct {
		field Field
		want  float64
		valid bool
	}{
		{Home, 0.3214, true},
		{Away, -0.3214, true},
		{Neutral, 0, true},
		{Field(3), 0, false},
	} {
		got, ok := tc.field.logOdds()
		if got != tc.want || ok != tc.valid {
			t.Errorf("field %d: got (%g, %t), want (%g, %t)", tc.field, got, ok, tc.want, tc.valid)
		}
	}
}
