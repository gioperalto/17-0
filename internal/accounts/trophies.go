package accounts

import (
	"context"
	"time"
)

type Trophy struct {
	ID         string    `json:"id"`
	UnlockedAt time.Time `json:"unlocked_at"`
	Source     string    `json:"source"`
}

func (s *Store) Trophies(ctx context.Context, token string) ([]Trophy, error) {
	player, err := s.Current(ctx, token)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT achievement_id,unlocked_at,
   CASE WHEN verified_at IS NULL THEN 'legacy' ELSE 'server' END
   FROM player_trophies WHERE player_id=$1 ORDER BY achievement_id`, player.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	trophies := make([]Trophy, 0)
	for rows.Next() {
		var t Trophy
		if err = rows.Scan(&t.ID, &t.UnlockedAt, &t.Source); err != nil {
			return nil, err
		}
		trophies = append(trophies, t)
	}
	return trophies, rows.Err()
}

// RecordTrophies accepts only catalog IDs filtered by the HTTP layer. The
// verified flag is for trusted simulation results, never client input.
func (s *Store) RecordTrophies(ctx context.Context, token, playerID string, ids []string, verified, publishBrowser bool) error {
	hash, err := credentialHash(token)
	if err != nil {
		return err
	}
	var allowed bool
	err = s.DB.QueryRowContext(ctx, `WITH authorized AS MATERIALIZED (
    SELECT player_id FROM player_sessions WHERE token_hash=$1 AND player_id=$2 AND expires_at>now()
 ), written AS (
    INSERT INTO player_trophies (player_id, achievement_id, verified_at, browser_published_at)
    SELECT player_id, achievement_id, CASE WHEN $4 THEN now() END, CASE WHEN $5 AND NOT $4 THEN now() END
    FROM authorized CROSS JOIN (SELECT DISTINCT unnest($3::text[]) AS achievement_id) AS awards
    ORDER BY achievement_id
    ON CONFLICT (player_id,achievement_id) DO UPDATE SET
      verified_at=COALESCE(player_trophies.verified_at, EXCLUDED.verified_at),
      browser_published_at=COALESCE(player_trophies.browser_published_at, EXCLUDED.browser_published_at)
    WHERE (player_trophies.verified_at IS NULL AND EXCLUDED.verified_at IS NOT NULL)
       OR (player_trophies.browser_published_at IS NULL AND EXCLUDED.browser_published_at IS NOT NULL)
 ) SELECT EXISTS (SELECT 1 FROM authorized)`, hash, playerID, ids, verified, publishBrowser).Scan(&allowed)
	if err == nil && !allowed {
		return ErrUnauthorized
	}
	return err
}
