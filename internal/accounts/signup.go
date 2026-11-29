package accounts

import (
	"context"
	"database/sql"
	"time"
)

// SignupLimitError reports how long to wait before reserving another signup.
type SignupLimitError struct{ RetryAfter int }

func (*SignupLimitError) Error() string { return "signup budget exhausted" }

// reserveSignup serializes signups across app replicas without trusting client
// network headers. The reservation rolls back if account creation fails.
func reserveSignup(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(170002)`); err != nil {
		return err
	}
	var now time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return err
	}
	minute, day := now.Add(-time.Minute), now.Add(-24*time.Hour)
	var recent, daily int
	var minuteFirst, dayFirst sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE created_at > $1), min(created_at) FILTER (WHERE created_at > $1), count(*), min(created_at) FROM account_signups WHERE created_at > $2`, minute, day).Scan(&recent, &minuteFirst, &daily, &dayFirst); err != nil {
		return err
	}
	var wait time.Duration
	if recent >= 20 {
		wait = minuteFirst.Time.Sub(minute)
	}
	if daily >= 300 {
		wait = max(wait, dayFirst.Time.Sub(day))
	}
	if wait > 0 {
		return &SignupLimitError{RetryAfter: int((wait + time.Second - 1) / time.Second)}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM account_signups WHERE created_at <= $1`, day); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO account_signups(created_at) VALUES($1)`, now)
	return err
}
