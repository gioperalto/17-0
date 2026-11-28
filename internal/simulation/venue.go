package simulation

// Field is the physical site from the drafted team's perspective, not the
// schedule's designated home/away slot. A designated home game can be neutral.
type Field uint8

const (
	Neutral Field = iota
	Home
	Away
)

func (f Field) logOdds() (float64, bool) {
	const homeFieldLogOdds = 0.3214 // Historical calibration, not a site assignment rule.
	switch f {
	case Neutral:
		return 0, true
	case Home:
		return homeFieldLogOdds, true
	case Away:
		return -homeFieldLogOdds, true
	default:
		return 0, false
	}
}
