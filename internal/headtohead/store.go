package headtohead

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/gioperalto/17-0/internal/draft"
)

var (
	ErrMissing  = errors.New("match not found")
	ErrBusy     = errors.New("player already in an active match")
	ErrConflict = errors.New("draft revision conflict")
	ErrPick     = errors.New("ineligible pick")
	ErrMode     = errors.New("invalid ranked mode")
)

type Mode string

const (
	Standard Mode = "standard"
	Pro      Mode = "pro"
)

func (m Mode) Valid() bool { return m == Standard || m == Pro }

const schema = `
CREATE TABLE h2h_queue (
 player_id text PRIMARY KEY REFERENCES players(id),
 joined_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE h2h_matches (
 id text PRIMARY KEY,
 ranked boolean NOT NULL,
 deadline timestamptz NOT NULL,
 settled_at timestamptz,
 state jsonb NOT NULL
);
CREATE INDEX h2h_due ON h2h_matches(deadline, id) WHERE settled_at IS NULL;
CREATE TABLE h2h_members (
 match_id text NOT NULL REFERENCES h2h_matches(id),
 player_id text NOT NULL REFERENCES players(id),
 seat smallint NOT NULL CHECK (seat IN (0,1)),
 score_before integer NOT NULL CHECK (score_before BETWEEN 0 AND 2400),
 active boolean NOT NULL DEFAULT true,
 PRIMARY KEY (match_id, player_id),
 UNIQUE (match_id, seat)
);
CREATE UNIQUE INDEX h2h_one_active ON h2h_members(player_id) WHERE active;
CREATE INDEX h2h_member_history ON h2h_members(player_id);
CREATE TABLE h2h_rating_events (
 match_id text NOT NULL,
 player_id text NOT NULL,
 score_before integer NOT NULL CHECK (score_before BETWEEN 0 AND 2400),
 score_after integer NOT NULL CHECK (score_after BETWEEN 0 AND 2400),
 won boolean NOT NULL,
 PRIMARY KEY (match_id, player_id),
 FOREIGN KEY (match_id, player_id) REFERENCES h2h_members(match_id, player_id)
);`

const rankedModesMigration = `
ALTER TABLE players
 ADD COLUMN pro_score integer NOT NULL DEFAULT 1000 CHECK (pro_score BETWEEN 0 AND 2400),
 ADD COLUMN pro_wins integer NOT NULL DEFAULT 0 CHECK (pro_wins >= 0),
 ADD COLUMN pro_losses integer NOT NULL DEFAULT 0 CHECK (pro_losses >= 0);
ALTER TABLE h2h_queue ADD COLUMN mode text NOT NULL DEFAULT 'standard' CHECK (mode IN ('standard','pro'));
CREATE INDEX h2h_queue_mode ON h2h_queue(mode);
ALTER TABLE h2h_matches ADD COLUMN mode text NOT NULL DEFAULT 'standard' CHECK (mode IN ('standard','pro') AND (ranked OR mode='standard'));
INSERT INTO h2h_schema_version VALUES (3);`

// Store keeps the queue and all authoritative match state in PostgreSQL.
type Store struct {
	db     *sql.DB
	source draft.Source
}

func Open(ctx context.Context, db *sql.DB, source draft.Source) (*Store, error) {
	if db == nil {
		return nil, errors.New("H2H database required")
	}
	if _, err := draft.New(source, nil); err != nil {
		return nil, err
	}
	err := transact(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(170, 21000)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS h2h_schema_version (version integer PRIMARY KEY)`); err != nil {
			return err
		}
		var version int
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(max(version),0) FROM h2h_schema_version`).Scan(&version); err != nil {
			return err
		}
		switch version {
		case 0:
			if _, err := tx.ExecContext(ctx, schema); err != nil {
				return err
			}
			fallthrough
		case 1:
			if _, err := tx.ExecContext(ctx, `ALTER TABLE h2h_queue ADD COLUMN expires_at timestamptz NOT NULL DEFAULT '-infinity'; CREATE INDEX h2h_queue_expiry ON h2h_queue(expires_at)`); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO h2h_schema_version VALUES (2)`); err != nil {
				return err
			}
			fallthrough
		case 2:
			_, err := tx.ExecContext(ctx, rankedModesMigration)
			return err
		case 3:
			return nil
		default:
			return fmt.Errorf("unsupported H2H schema version %d", version)
		}
	})
	if err != nil {
		return nil, fmt.Errorf("initialize H2H schema: %w", err)
	}
	return &Store{db, source}, nil
}

func transact(ctx context.Context, db *sql.DB, act func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := act(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Serialize claims, queue switches, cancellations and challenge creation
// across both pools to preserve the global one-active-match invariant.
// This lock is never taken by a match reader or settlement worker.
func queueLock(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(170, 21001)`)
	return err
}

type QueueStatus struct {
	Status  string `json:"status"`
	MatchID string `json:"match_id,omitempty"`
	Mode    Mode   `json:"mode"`
}

func (s *Store) Queue(ctx context.Context, player string, mode Mode) (QueueStatus, error) {
	if !mode.Valid() {
		return QueueStatus{}, ErrMode
	}
	return queueStatus(ctx, s.db, player, mode)
}

type querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func queueStatus(ctx context.Context, q querier, player string, mode Mode) (QueueStatus, error) {
	var out QueueStatus
	err := q.QueryRowContext(ctx, `
 SELECT status, match_id, mode FROM (
  SELECT CASE WHEN m.active THEN 'matched' ELSE 'settled' END AS status,
    g.id AS match_id, g.mode, CASE WHEN m.active THEN 1 ELSE 3 END AS priority, g.settled_at
  FROM h2h_members m JOIN h2h_matches g ON g.id=m.match_id WHERE m.player_id=$1 AND (m.active OR g.mode=$2)
  UNION ALL SELECT 'waiting', '', mode, 2, NULL FROM h2h_queue WHERE player_id=$1 AND mode=$2 AND expires_at > clock_timestamp()
  UNION ALL SELECT 'idle', '', $2, 4, NULL
 ) candidates ORDER BY priority, settled_at DESC, match_id LIMIT 1`, player, mode).Scan(&out.Status, &out.MatchID, &out.Mode)
	return out, err
}

// Renew extends an existing live entry without changing its FIFO position.
// An expired or cancelled entry requires a new explicit join.
func (s *Store) Renew(ctx context.Context, player string, mode Mode) (out QueueStatus, err error) {
	if !mode.Valid() {
		return out, ErrMode
	}
	err = transact(ctx, s.db, func(tx *sql.Tx) error {
		if err := queueLock(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE h2h_queue SET expires_at=statement_timestamp()+interval '30 seconds' WHERE player_id=$1 AND mode=$2 AND expires_at > statement_timestamp()`, player, mode); err != nil {
			return err
		}
		var e error
		out, e = queueStatus(ctx, tx, player, mode)
		return e
	})
	return out, err
}

func (s *Store) Cancel(ctx context.Context, player string, mode Mode) (out QueueStatus, err error) {
	if !mode.Valid() {
		return out, ErrMode
	}
	err = transact(ctx, s.db, func(tx *sql.Tx) error {
		if err := queueLock(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM h2h_queue WHERE player_id=$1 AND mode=$2`, player, mode); err != nil {
			return err
		}
		var e error
		out, e = queueStatus(ctx, tx, player, mode)
		return e
	})
	return out, err
}

func (s *Store) Join(ctx context.Context, player string, mode Mode) (out QueueStatus, err error) {
	if !mode.Valid() {
		return out, ErrMode
	}
	err = transact(ctx, s.db, func(tx *sql.Tx) error {
		if err := queueLock(ctx, tx); err != nil {
			return err
		}
		status, err := queueStatus(ctx, tx, player, mode)
		if err != nil {
			return err
		}
		if status.Status == "matched" {
			out = status
			return nil
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM h2h_queue WHERE expires_at <= statement_timestamp()`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO h2h_queue(player_id,mode,expires_at) VALUES($1,$2,statement_timestamp()+interval '30 seconds')
 ON CONFLICT (player_id) DO UPDATE SET mode=EXCLUDED.mode, expires_at=EXCLUDED.expires_at,
 joined_at=CASE WHEN h2h_queue.mode=EXCLUDED.mode THEN h2h_queue.joined_at ELSE EXCLUDED.joined_at END`, player, mode); err != nil {
			return err
		}
		var entrant QueueEntry
		entrant.PlayerID = player
		if err := tx.QueryRowContext(ctx, `SELECT CASE WHEN $2='pro' THEN pro_score ELSE score END FROM players WHERE id=$1`, player, mode).Scan(&entrant.Score); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT q.player_id,CASE WHEN q.mode='pro' THEN p.pro_score ELSE p.score END,q.joined_at FROM h2h_queue q JOIN players p ON p.id=q.player_id WHERE q.player_id<>$1 AND q.mode=$2 AND q.expires_at > statement_timestamp()`, player, mode)
		if err != nil {
			return err
		}
		var candidates []QueueEntry
		for rows.Next() {
			var candidate QueueEntry
			if err := rows.Scan(&candidate.PlayerID, &candidate.Score, &candidate.Joined); err != nil {
				rows.Close()
				return err
			}
			candidates = append(candidates, candidate)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		opponent, ok := FindOpponent(entrant, candidates)
		if !ok {
			out = QueueStatus{Status: "waiting", Mode: mode}
			return nil
		}
		id, err := s.createMatch(ctx, tx, opponent.PlayerID, player, true, mode)
		if err != nil {
			return err
		}
		out = QueueStatus{Status: "matched", MatchID: id, Mode: mode}
		return nil
	})
	return out, err
}

// CreateChallenge creates an unranked match inside invitation acceptance's
// transaction. The caller must roll back on error. It must not already hold
// locks on either player row.
func (s *Store) CreateChallenge(ctx context.Context, tx *sql.Tx, a, b string) (string, error) {
	if a == b || a == "" || b == "" {
		return "", ErrBusy
	}
	if err := queueLock(ctx, tx); err != nil {
		return "", err
	}
	var busy bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM h2h_members WHERE active AND player_id IN ($1,$2))`, a, b).Scan(&busy); err != nil {
		return "", err
	}
	if busy {
		return "", ErrBusy
	}
	return s.createMatch(ctx, tx, a, b, false, Standard)
}

func (s *Store) createMatch(ctx context.Context, tx *sql.Tx, a, b string, ranked bool, mode Mode) (string, error) {
	state := matchState{Version: 1}
	rand.Read(state.Seed[:])
	for side := range state.Drafts {
		engine, err := s.engine(state.Seed, side, 0)
		if err != nil {
			return "", err
		}
		state.Drafts[side], err = engine.Start()
		if err != nil {
			return "", err
		}
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	id := hex.EncodeToString(nonce[:])
	data, err := json.Marshal(state)
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO h2h_matches(id,ranked,deadline,state,mode) VALUES($1,$2,clock_timestamp()+interval '60 seconds',$3::jsonb,$4)`, id, ranked, string(data), mode); err != nil {
		return "", err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO h2h_members(match_id,player_id,seat,score_before) SELECT $1,id,CASE WHEN id=$2 THEN 0 ELSE 1 END,CASE WHEN $4='pro' THEN pro_score ELSE score END FROM players WHERE id IN ($2,$3)`, id, a, b, mode)
	if err != nil {
		return "", err
	}
	if n, err := res.RowsAffected(); err != nil || n != 2 {
		return "", fmt.Errorf("missing H2H participant: %w", errors.Join(err, ErrMissing))
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM h2h_queue WHERE player_id IN ($1,$2)`, a, b); err != nil {
		return "", err
	}
	return id, nil
}
