package headtohead

import (
	"context"
	"database/sql"
)

const (
	AwardPro            = "h2h-pro"
	AwardElite          = "h2h-elite"
	AwardTen            = "h2h-ten"
	AwardFive           = "h2h-five"
	AwardUpset          = "h2h-upset"
	AwardGiant          = "h2h-giant"
	AwardFirst          = "h2h-first"
	AwardTopTen         = "h2h-top-ten"
	AwardQuickPlayFirst = "quickplay-first"

	proLeague   = 3 // Pro League begins at 1200.
	eliteLeague = 5 // Elite League begins at 2000.
	winStreak   = 10
	lossStreak  = 5
)

// Keep this separate from the queue lock: settlement already owns a match
// row, and must never wait for a matchmaking transaction to finish claiming.
const rankedSettlementLock = `SELECT pg_advisory_xact_lock(170, 21002)`

type earnedAward struct{ player, key string }

func eventAwardKeys(before, after, opponentBefore int, won bool, streak int) []string {
	var keys []string
	from, to := League(before), League(after)
	if from < proLeague && to >= proLeague {
		keys = append(keys, AwardPro)
	}
	if from < eliteLeague && to >= eliteLeague {
		keys = append(keys, AwardElite)
	}
	if won {
		gap := League(opponentBefore) - from
		if gap >= 1 {
			keys = append(keys, AwardUpset)
		}
		if gap >= 2 {
			keys = append(keys, AwardGiant)
		}
		if streak >= winStreak {
			keys = append(keys, AwardTen)
		}
	} else if streak >= lossStreak {
		keys = append(keys, AwardFive)
	}
	return keys
}

func currentStreak(ctx context.Context, tx *sql.Tx, player, matchID string, won bool) (int, error) {
	// Count the current result, then walk the earlier games on this ladder.
	rows, err := tx.QueryContext(ctx, `SELECT e.won FROM h2h_members m
		JOIN h2h_rating_events e USING (match_id, player_id)
		JOIN h2h_matches g ON g.id=m.match_id
		WHERE m.player_id=$1 AND g.id<>$2 AND g.ranked AND g.settled_at IS NOT NULL AND g.mode=$3
		ORDER BY g.settled_at DESC, g.id DESC LIMIT $4`, player, matchID, Pro, max(winStreak, lossStreak)-1)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 1
	for rows.Next() {
		var priorWin bool
		if err := rows.Scan(&priorWin); err != nil {
			return 0, err
		}
		if priorWin != won {
			break
		}
		n++
	}
	return n, rows.Err()
}

func settlementAwards(ctx context.Context, tx *sql.Tx, m *match) error {
	awards, err := placementAwards(ctx, tx)
	if err != nil {
		return err
	}
	for side, player := range m.members {
		won := side == m.Outcome.Winner
		streak, err := currentStreak(ctx, tx, player.id, m.id, won)
		if err != nil {
			return err
		}
		for _, key := range eventAwardKeys(player.score, m.Outcome.After[side], m.members[1-side].score, won, streak) {
			awards = append(awards, earnedAward{player.id, key})
		}
	}
	return recordAwards(ctx, tx, awards)
}

func placementAwards(ctx context.Context, tx *sql.Tx) ([]earnedAward, error) {
	// Rank every account first, THEN filter out accounts that haven't played.
	// Recheck the entire top 10, not just this match's participants: a loss
	// can promote a player who wasn't in the match.
	rows, err := tx.QueryContext(ctx, `SELECT id, place FROM (
  SELECT id, pro_wins, pro_losses, row_number() OVER (ORDER BY `+ProRankingOrder+`) AS place
  FROM players ORDER BY `+ProRankingOrder+` LIMIT 10
 ) top WHERE pro_wins > 0 OR pro_losses > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var awards []earnedAward
	for rows.Next() {
		var id string
		var place int
		if err := rows.Scan(&id, &place); err != nil {
			return nil, err
		}
		awards = append(awards, earnedAward{id, AwardTopTen})
		if place == 1 {
			awards = append(awards, earnedAward{id, AwardFirst})
		}
	}
	return awards, rows.Err()
}

func recordAwards(ctx context.Context, tx *sql.Tx, awards []earnedAward) error {
	if len(awards) == 0 {
		return nil
	}
	players, keys := make([]string, 0, len(awards)), make([]string, 0, len(awards))
	for _, a := range awards {
		players = append(players, a.player)
		keys = append(keys, a.key)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO player_trophies (player_id, achievement_id, verified_at)
		SELECT player_id, achievement_id, now() FROM unnest($1::text[], $2::text[]) AS a(player_id, achievement_id)
		ORDER BY player_id, achievement_id
		ON CONFLICT (player_id, achievement_id) DO UPDATE SET verified_at=EXCLUDED.verified_at
		WHERE player_trophies.verified_at IS NULL`, players, keys)
	return err
}
