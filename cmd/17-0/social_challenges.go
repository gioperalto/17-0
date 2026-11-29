package main

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"
)

const (
	challengeLifetime   = 10 * time.Minute
	challengeRateWindow = time.Minute
	challengeRateLimit  = 5
)

// errSocialMatchUnavailable marks a retryable conflict, such as either
// participant being in another active match.
var errSocialMatchUnavailable = errors.New("cannot start unranked match")

type socialChallenge struct {
	ID        string    `json:"id"`
	Sender    string    `json:"sender"`
	Recipient string    `json:"recipient"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	Ranked    bool      `json:"ranked"`
	MatchID   string    `json:"matchId,omitempty"`
}

func (c *socialChallenge) utc() {
	c.CreatedAt, c.ExpiresAt = c.CreatedAt.UTC(), c.ExpiresAt.UTC()
}

func (s socialHTTP) listChallenges(w http.ResponseWriter, r *http.Request, id string) {
	rows, err := s.accounts.db.QueryContext(r.Context(), `
		SELECT c.id, a.handle, b.handle,
			CASE WHEN c.status='pending' AND c.expires_at <= statement_timestamp() THEN 'expired' ELSE c.status END,
			c.created_at, c.expires_at, COALESCE(c.match_id, '')
		FROM player_challenges c JOIN players a ON a.id = c.sender_id JOIN players b ON b.id = c.recipient_id
		WHERE c.sender_id = $1 OR c.recipient_id = $1
		ORDER BY (c.status='pending' AND c.expires_at > statement_timestamp()) DESC, c.created_at DESC, c.id DESC LIMIT 100`, id)
	if err != nil {
		gameError(w, http.StatusInternalServerError, "social_error")
		return
	}
	defer rows.Close()
	v := struct {
		Challenges []socialChallenge `json:"challenges"`
	}{Challenges: []socialChallenge{}}
	for rows.Next() {
		var c socialChallenge
		if err := rows.Scan(&c.ID, &c.Sender, &c.Recipient, &c.Status, &c.CreatedAt, &c.ExpiresAt, &c.MatchID); err != nil {
			gameError(w, http.StatusInternalServerError, "social_error")
			return
		}
		c.utc()
		v.Challenges = append(v.Challenges, c)
	}
	if rows.Err() != nil {
		gameError(w, http.StatusInternalServerError, "social_error")
		return
	}
	writeGameJSON(w, http.StatusOK, v)
}

func (s socialHTTP) sendChallenge(w http.ResponseWriter, r *http.Request, sender string) {
	var input struct {
		Handle string `json:"handle"`
	}
	if !readGameJSON(w, r, &input) {
		return
	}
	if input.Handle == "" {
		gameError(w, http.StatusBadRequest, "handle_required")
		return
	}
	internalError := func() { gameError(w, http.StatusInternalServerError, "social_error") }
	ctx := r.Context()
	tx, err := s.accounts.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		internalError()
		return
	}
	defer tx.Rollback()
	// Serialize invitation creation per sender so concurrent sends cannot
	// exceed the rolling limit. Do not lock a player row: matchmaking and
	// the challenge foreign keys also access those rows.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(17017, hashtext($1))`, sender); err != nil {
		internalError()
		return
	}
	c := socialChallenge{ID: rand.Text(), Recipient: input.Handle, Status: "pending"}
	var recipient string
	err = tx.QueryRowContext(ctx, `SELECT id FROM players WHERE handle=$1`, input.Handle).Scan(&recipient)
	if errors.Is(err, sql.ErrNoRows) {
		gameError(w, http.StatusNotFound, "profile_not_found")
		return
	}
	if err != nil {
		internalError()
		return
	}
	if sender == recipient {
		gameError(w, http.StatusBadRequest, "self_challenge")
		return
	}
	if err := tx.QueryRowContext(ctx, `SELECT handle, clock_timestamp() FROM players WHERE id=$1`, sender).Scan(&c.Sender, &c.CreatedAt); err != nil {
		internalError()
		return
	}
	c.ExpiresAt = c.CreatedAt.Add(challengeLifetime)
	if _, err := tx.ExecContext(ctx, `UPDATE player_challenges SET status='expired'
		WHERE sender_id=$1 AND recipient_id=$2 AND status='pending' AND expires_at <= $3`, sender, recipient, c.CreatedAt); err != nil {
		internalError()
		return
	}
	var pending bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM player_challenges
		WHERE sender_id=$1 AND recipient_id=$2 AND status='pending')`, sender, recipient).Scan(&pending); err != nil {
		internalError()
		return
	}
	if pending {
		gameError(w, http.StatusConflict, "challenge_already_pending")
		return
	}
	var count int
	var oldest sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT count(*), min(created_at) FROM player_challenges
		WHERE sender_id=$1 AND created_at > $2`, sender, c.CreatedAt.Add(-challengeRateWindow)).Scan(&count, &oldest); err != nil {
		internalError()
		return
	}
	if count >= challengeRateLimit {
		seconds := max(1, int(math.Ceil(oldest.Time.Add(challengeRateWindow).Sub(c.CreatedAt).Seconds())))
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		gameError(w, http.StatusTooManyRequests, "challenge_rate_limited")
		return
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO player_challenges (id,sender_id,recipient_id,status,created_at,expires_at)
		VALUES ($1,$2,$3,'pending',$4,$5)`, c.ID, sender, recipient, c.CreatedAt, c.ExpiresAt); err != nil {
		internalError()
		return
	}
	if err := tx.Commit(); err != nil {
		internalError()
		return
	}
	c.utc()
	writeGameJSON(w, http.StatusCreated, c)
}

func (s socialHTTP) transitionChallenge(target string) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, r *http.Request, actor string) {
		internalError := func() { gameError(w, http.StatusInternalServerError, "social_error") }
		ctx := r.Context()
		tx, err := s.accounts.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			internalError()
			return
		}
		defer tx.Rollback()
		var c socialChallenge
		var sender, recipient string
		// Authorize by role before taking the row lock and treat unknown and
		// unauthorized IDs identically. Locking ensures at most one match.
		err = tx.QueryRowContext(ctx, `
			SELECT c.id, c.sender_id, c.recipient_id, a.handle, b.handle, c.status, c.created_at, c.expires_at, COALESCE(c.match_id,'')
			FROM player_challenges c JOIN players a ON a.id=c.sender_id JOIN players b ON b.id=c.recipient_id
			WHERE c.id=$1 AND (CASE WHEN $3::boolean THEN c.sender_id ELSE c.recipient_id END)=$2
			FOR UPDATE OF c`, r.PathValue("id"), actor, target == "cancelled").
			Scan(&c.ID, &sender, &recipient, &c.Sender, &c.Recipient, &c.Status, &c.CreatedAt, &c.ExpiresAt, &c.MatchID)
		if errors.Is(err, sql.ErrNoRows) {
			gameError(w, http.StatusNotFound, "challenge_not_found")
			return
		}
		if err != nil {
			internalError()
			return
		}
		c.utc()
		if c.Status == target {
			writeGameJSON(w, http.StatusOK, c)
			return
		}
		if c.Status != "pending" {
			gameError(w, http.StatusConflict, "challenge_not_pending")
			return
		}
		var now time.Time
		if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			internalError()
			return
		}
		if !now.Before(c.ExpiresAt) {
			gameError(w, http.StatusConflict, "challenge_expired")
			return
		}
		if target == "accepted" {
			if s.createMatch == nil {
				gameError(w, http.StatusServiceUnavailable, "h2h_unavailable")
				return
			}
			c.MatchID, err = s.createMatch(ctx, tx, sender, recipient)
			if errors.Is(err, errSocialMatchUnavailable) {
				gameError(w, http.StatusConflict, "match_unavailable")
				return
			}
			if err != nil || c.MatchID == "" {
				internalError()
				return
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE player_challenges SET status=$2, match_id=NULLIF($3,'') WHERE id=$1`, c.ID, target, c.MatchID); err != nil {
			internalError()
			return
		}
		if err := tx.Commit(); err != nil {
			internalError()
			return
		}
		c.Status = target
		writeGameJSON(w, http.StatusOK, c)
	}
}
