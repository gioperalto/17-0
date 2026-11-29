package headtohead

// RankingOrder is the SQL ordering of the players table for global ranked
// positions, including accounts that have not played a ranked game yet. Keep
// the immutable handle last so every position is unique, even at the score cap.
const RankingOrder = `score DESC, wins DESC, losses ASC, handle COLLATE "C" ASC`

// ProRankingOrder applies the same tiebreakers to the independent Pro record.
const ProRankingOrder = `pro_score DESC, pro_wins DESC, pro_losses ASC, handle COLLATE "C" ASC`
