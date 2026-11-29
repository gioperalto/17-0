package accounts

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
)

func migrateRecovery(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `CREATE TABLE pending_account_recovery (
  player_id text PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
  token_hash bytea UNIQUE NOT NULL,
  new_hash bytea NOT NULL,
  expires_at timestamptz NOT NULL
 ); INSERT INTO account_schema_version VALUES (3)`)
	return err
}

// ConfirmRecovery promotes the pending token to a normal session only after
// the browser acknowledges possession of the replacement code.
func (s *Store) ConfirmRecovery(ctx context.Context, token, code string) error {
	sessionHash, err := credentialHash(token)
	if err != nil {
		return err
	}
	newHash, err := credentialHash(code)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM players WHERE id=COALESCE(
  (SELECT player_id FROM pending_account_recovery WHERE token_hash=$1),
  (SELECT player_id FROM player_sessions WHERE token_hash=$1)
 ) FOR UPDATE`, sessionHash).Scan(&id); err != nil {
		return authError(err)
	}
	var pendingHash []byte
	err = tx.QueryRowContext(ctx, `SELECT new_hash FROM pending_account_recovery
  WHERE player_id=$1 AND token_hash=$2 AND expires_at>clock_timestamp()`, id, sessionHash).Scan(&pendingHash)
	if errors.Is(err, sql.ErrNoRows) {
		// A lost confirmation response can be retried with the same cookie/code.
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM players p JOIN player_sessions s ON s.player_id=p.id WHERE p.id=$1 AND s.token_hash=$2 AND s.expires_at>clock_timestamp() AND p.recovery_hash=$3)`, id, sessionHash, newHash).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ErrUnauthorized
		}
		return tx.Commit()
	}
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(pendingHash, newHash) != 1 {
		return ErrUnauthorized
	}
	if _, err = tx.ExecContext(ctx, `UPDATE players SET recovery_hash=$2 WHERE id=$1`, id, newHash); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM player_sessions WHERE player_id=$1`, id); err != nil {
		return err
	}
	if err = insertSession(ctx, tx, Credentials{Player: Player{ID: id}, Session: token}); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM pending_account_recovery WHERE player_id=$1`, id); err != nil {
		return err
	}
	return tx.Commit()
}
