package headtohead

// ProRankingOrder applies the same tiebreakers to the independent Pro record.
const ProRankingOrder = `pro_score DESC, pro_wins DESC, pro_losses ASC, handle COLLATE "C" ASC`

// Only accounts with a settled Quick Play result have a standings row.
const QuickPlayRankingFrom = ` FROM quickplay_standings s JOIN players p ON p.id=s.player_id`
const QuickPlayRankingOrder = `s.wins DESC, s.losses ASC, p.handle COLLATE "C" ASC`
