package simulation

// Base game log odds for an elite roster before site and opponent adjustments
// and the record-aware finish weighting. These are game design targets, not
// NFL predictions. Equal ownership and coaching at 20, 50, 80 anchor the
// weak-division reference slate in TestHealthyEliteWeakDivisionTargets.
const (
	EliteWeakerCoachingLogOdds  = 0.7708531
	EliteAverageCoachingLogOdds = 1.16914235
	EliteStrongCoachingLogOdds  = 1.60
)
