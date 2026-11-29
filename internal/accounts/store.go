package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

//go:embed schema.sql
var schemaV1 string

const SessionLifetime = 30 * 24 * time.Hour

var ErrUnauthorized = errors.New("account credentials invalid or expired")

type Store struct{ DB *sql.DB }

type Player struct {
	ID     string `json:"-"`
	Handle string `json:"handle"`
}

type Credentials struct {
	Player
	RecoveryCode string `json:"recovery_code"`
	Session      string `json:"-"`
}

func Open(ctx context.Context, dsn string) (*Store, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(12)
	db.SetMaxIdleConns(4)
	if err = migrate(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("account migration: %w", err)
	}
	return &Store{DB: db}, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Serialize migration and record the version transactionally with the DDL.
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(170001)`); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS account_schema_version (version integer PRIMARY KEY)`); err != nil {
		return err
	}
	var version int
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0) FROM account_schema_version`).Scan(&version); err != nil {
		return err
	}
	switch version {
	case 0:
		if _, err = tx.ExecContext(ctx, schemaV1); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO account_schema_version VALUES (1)`); err != nil {
			return err
		}
		fallthrough
	case 1:
		if _, err = tx.ExecContext(ctx, `
   CREATE TABLE account_signups (created_at timestamptz NOT NULL);
   CREATE INDEX account_signups_created_at ON account_signups(created_at);
   INSERT INTO account_schema_version VALUES (2);
  `); err != nil {
			return err
		}
		fallthrough
	case 2:
		if err := migrateRecovery(ctx, tx); err != nil {
			return err
		}
		fallthrough
	case 3:
		if _, err = tx.ExecContext(ctx, `
   ALTER TABLE player_trophies ADD COLUMN browser_published_at timestamptz;
   INSERT INTO account_schema_version VALUES (4);
  `); err != nil {
			return err
		}
	case 4:
	default:
		return fmt.Errorf("unsupported schema version %d", version)
	}
	return tx.Commit()
}

var encoding = base64.RawURLEncoding.Strict()

func secret(n int) string { return encoding.EncodeToString(randBytes(n)) }

func randBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b) // Go 1.26's crypto/rand terminates on entropy failure.
	return b
}

func digest(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }

func credentialHash(s string) ([]byte, error) {
	if len(s) != encoding.EncodedLen(32) {
		return nil, ErrUnauthorized
	}
	if b, err := encoding.DecodeString(s); err != nil || len(b) != 32 {
		return nil, ErrUnauthorized
	}
	return digest(s), nil
}

func (s *Store) Create(ctx context.Context) (Credentials, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Credentials{}, err
	}
	defer tx.Rollback()
	if err := reserveSignup(ctx, tx); err != nil {
		return Credentials{}, err
	}
	c := Credentials{RecoveryCode: secret(32), Session: secret(32)}
	for range 5 {
		c.Player = Player{ID: secret(16), Handle: generatedHandle()}
		var id string
		err = tx.QueryRowContext(ctx, `INSERT INTO players (id,handle,recovery_hash) VALUES ($1,$2,$3)
     ON CONFLICT (handle) DO NOTHING RETURNING id`, c.ID, c.Handle, digest(c.RecoveryCode)).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return Credentials{}, err
		}
		if err = insertSession(ctx, tx, c); err != nil {
			return Credentials{}, err
		}
		if err = tx.Commit(); err != nil {
			return Credentials{}, err
		}
		return c, nil
	}
	return Credentials{}, errors.New("could not allocate a unique handle")
}

func insertSession(ctx context.Context, tx *sql.Tx, c Credentials) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO player_sessions (token_hash,player_id,expires_at)
   VALUES ($1,$2,now()+make_interval(secs => $3))`, digest(c.Session), c.ID, SessionLifetime.Seconds())
	return err
}

func (s *Store) Recover(ctx context.Context, code string) (Credentials, error) {
	hash, err := credentialHash(code)
	if err != nil {
		return Credentials{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Credentials{}, err
	}
	defer tx.Rollback()
	c := Credentials{RecoveryCode: secret(32), Session: secret(32)}
	err = tx.QueryRowContext(ctx, `SELECT id,handle FROM players WHERE recovery_hash=$1 FOR UPDATE`, hash).Scan(&c.ID, &c.Handle)
	if err != nil {
		return Credentials{}, authError(err)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO pending_account_recovery(player_id,token_hash,new_hash,expires_at)
		VALUES ($1,$2,$3,clock_timestamp()+interval '10 minutes')
		ON CONFLICT (player_id) DO UPDATE SET token_hash=EXCLUDED.token_hash,new_hash=EXCLUDED.new_hash,expires_at=EXCLUDED.expires_at`,
		c.ID, digest(c.Session), digest(c.RecoveryCode)); err != nil {
		return Credentials{}, err
	}
	if err = tx.Commit(); err != nil {
		return Credentials{}, err
	}
	return c, nil
}

func authError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUnauthorized
	}
	return err
}

func (s *Store) Current(ctx context.Context, token string) (Player, error) {
	hash, err := credentialHash(token)
	if err != nil {
		return Player{}, err
	}
	var p Player
	err = s.DB.QueryRowContext(ctx, `SELECT p.id,p.handle FROM players p JOIN player_sessions s ON s.player_id=p.id
   WHERE s.token_hash=$1 AND s.expires_at>now()`, hash).Scan(&p.ID, &p.Handle)
	return p, authError(err)
}

func (s *Store) Logout(ctx context.Context, token string) error {
	hash, err := credentialHash(token)
	if err != nil {
		return nil
	} // Logging out twice has the same effect.
	_, err = s.DB.ExecContext(ctx, `DELETE FROM player_sessions WHERE token_hash=$1`, hash)
	return err
}
