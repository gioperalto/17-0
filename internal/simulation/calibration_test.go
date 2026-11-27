package simulation

import (
	"math"
	"testing"
)

func TestEliteCoachingCalibration(t *testing.T) {
	for _, tc := range []struct {
		name          string
		logOdds, want float64
	}{
		{"weaker", EliteWeakerCoachingLogOdds, 0.002},
		{"average", EliteAverageCoachingLogOdds, 0.01},
		{"strong", EliteStrongCoachingLogOdds, 0.02},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := func(offset float64) float64 { return 1 / (1 + math.Exp(-(tc.logOdds + offset))) }
			got := math.Pow(p(0.3214)*p(-0.3214), 8) * p(0)
			if math.Abs(got/tc.want-1) > 0.05 {
				t.Errorf("perfect-season probability %.5f, want approximately %.5f", got, tc.want)
			}
		})
	}
}
