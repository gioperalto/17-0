package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gioperalto/17-0/internal/headtohead"
	"github.com/jackc/pgx/v5/pgconn"
)

type socialMatchCreator func(context.Context, *sql.Tx, string, string) (string, error)

const socialTimeout = 5 * time.Second

type socialHTTP struct {
	accounts    *accountHTTP
	createMatch socialMatchCreator
}

func registerSocial(mux *http.ServeMux, accounts *accountHTTP, createMatch socialMatchCreator, ingress ...*h2hAPI) {
	s := socialHTTP{accounts: accounts, createMatch: createMatch}
	mux.HandleFunc("GET /api/h2h/profiles/{handle}", func(w http.ResponseWriter, r *http.Request) {
		if accounts == nil {
			gameError(w, http.StatusServiceUnavailable, "h2h_unavailable")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), socialTimeout)
		defer cancel()
		s.profile(w, r.WithContext(ctx))
	})
	private := func(pattern string, handler func(http.ResponseWriter, *http.Request, string)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if accounts == nil {
				gameError(w, http.StatusServiceUnavailable, "h2h_unavailable")
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead && !sameGameOrigin(r) {
				gameError(w, http.StatusForbidden, "origin_forbidden")
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), socialTimeout)
			defer cancel()
			r = r.WithContext(ctx)
			id, ok := accounts.current(r)
			if !ok {
				gameError(w, http.StatusUnauthorized, "session_required")
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			handler(w, r, id)
		})
	}
	private("GET /api/h2h/contacts", s.listContacts)
	private("PUT /api/h2h/contacts/{handle}", s.addContact)
	private("DELETE /api/h2h/contacts/{handle}", s.removeContact)
	private("GET /api/h2h/challenges", s.listChallenges)
	private("POST /api/h2h/challenges", s.sendChallenge)
	accept := s.transitionChallenge("accepted")
	private("POST /api/h2h/challenges/{id}/accept", func(w http.ResponseWriter, r *http.Request, id string) {
		if len(ingress) == 0 {
			accept(w, r, id)
			return
		}
		if !ingress[0].admitMatchmaking(r.Context(), func() { accept(w, r, id) }) {
			matchmakingBusy(w)
		}
	})
	private("POST /api/h2h/challenges/{id}/decline", s.transitionChallenge("declined"))
	private("POST /api/h2h/challenges/{id}/cancel", s.transitionChallenge("cancelled"))
}

func migrateSocial(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('17-0 social schema'))`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS player_social_schema_version (version integer PRIMARY KEY CHECK (version > 0))`); err != nil {
		return err
	}
	var version int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(max(version), 0) FROM player_social_schema_version`).Scan(&version); err != nil {
		return err
	}
	switch version {
	case 1:
		return tx.Commit()
	case 0:
		// No released social schema predates this ledger. Refuse to adopt
		// tables with unknown constraints rather than guessing at repairs.
	default:
		return fmt.Errorf("unsupported social schema version %d", version)
	}
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE player_contacts (
			owner_id text NOT NULL REFERENCES players(id) ON DELETE CASCADE,
			contact_id text NOT NULL REFERENCES players(id) ON DELETE CASCADE,
			PRIMARY KEY (owner_id, contact_id),
			CHECK (owner_id <> contact_id)
		);
		CREATE TABLE player_challenges (
			id text PRIMARY KEY,
			sender_id text NOT NULL REFERENCES players(id) ON DELETE CASCADE,
			recipient_id text NOT NULL REFERENCES players(id) ON DELETE CASCADE,
			status text NOT NULL CHECK (status IN ('pending','accepted','declined','cancelled','expired')),
			created_at timestamptz NOT NULL,
			expires_at timestamptz NOT NULL,
			match_id text UNIQUE,
			CHECK (sender_id <> recipient_id),
			CHECK (created_at < expires_at),
			CHECK ((status = 'accepted') = (match_id IS NOT NULL))
		);
		CREATE UNIQUE INDEX player_challenges_pending_pair
			ON player_challenges (sender_id, recipient_id) WHERE status = 'pending';
		CREATE INDEX player_challenges_sender ON player_challenges (sender_id, created_at DESC);
		CREATE INDEX player_challenges_recipient ON player_challenges (recipient_id, created_at DESC);
		INSERT INTO player_social_schema_version VALUES (1);
	`); err != nil {
		return err
	}
	return tx.Commit()
}

type publicBadge struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Source string `json:"source"`
}

type publicProStanding struct {
	Score  int    `json:"score"`
	Wins   int    `json:"wins"`
	Losses int    `json:"losses"`
	Rank   int    `json:"rank"`
	League string `json:"league"`
}

type publicQuickPlayStanding struct {
	Wins   int `json:"wins"`
	Losses int `json:"losses"`
	Rank   int `json:"rank,omitempty"`
}

func (s socialHTTP) profile(w http.ResponseWriter, r *http.Request) {
	p := struct {
		Handle       string                  `json:"handle"`
		Score        int                     `json:"score"`
		Tier         int                     `json:"tier"`
		League       string                  `json:"league"`
		Rank         int                     `json:"rank"`
		Pro          *publicProStanding      `json:"pro,omitempty"`
		QuickPlay    publicQuickPlayStanding `json:"quickplay"`
		Wins         int                     `json:"wins"`
		Losses       int                     `json:"losses"`
		Achievements []string                `json:"achievements"`
		Badges       []publicBadge           `json:"badges"`
	}{Achievements: []string{}, Badges: []publicBadge{}, Score: headtohead.StartingScore}
	var ids []byte
	err := s.accounts.db.QueryRowContext(r.Context(), `
		SELECT p.handle, COALESCE((
			SELECT json_agg(json_build_object('id', t.achievement_id, 'verified', t.verified_at IS NOT NULL) ORDER BY t.achievement_id)
            FROM player_trophies t WHERE t.player_id = p.id
              AND (t.verified_at IS NOT NULL OR t.browser_published_at IS NOT NULL)
		), '[]'::json) FROM players p WHERE p.handle = $1`, r.PathValue("handle")).
		Scan(&p.Handle, &ids)
	if errors.Is(err, sql.ErrNoRows) {
		gameError(w, http.StatusNotFound, "profile_not_found")
		return
	}
	var earned []struct {
		ID       string `json:"id"`
		Verified bool   `json:"verified"`
	}
	if err != nil || json.Unmarshal(ids, &earned) != nil {
		gameError(w, http.StatusInternalServerError, "social_error")
		return
	}
	// Expose catalog badges only, and distinguish browser claims from verified awards.
	for _, entry := range earned {
		for _, award := range achievementCatalog {
			if award.ID == entry.ID {
				source := "legacy"
				if entry.Verified {
					source = "server"
					p.Achievements = append(p.Achievements, award.ID)
				}
				p.Badges = append(p.Badges, publicBadge{award.ID, award.Name, source})
				break
			}
		}
	}
	var pro publicProStanding
	err = s.accounts.db.QueryRowContext(r.Context(), `
		SELECT pro_score, pro_wins, pro_losses, rank FROM (
			SELECT handle, pro_score, pro_wins, pro_losses,
			       row_number() OVER (ORDER BY `+headtohead.ProRankingOrder+`) AS rank FROM players
		) ranked WHERE handle = $1`, p.Handle).Scan(&pro.Score, &pro.Wins, &pro.Losses, &pro.Rank)
	var pgErr *pgconn.PgError
	switch {
	case err == nil:
		pro.League = headtohead.LeagueName(pro.Score)
		p.Pro = &pro
		// Keep the top-level fields as Pro aliases, never as legacy standings.
		p.Score, p.Wins, p.Losses, p.Rank = pro.Score, pro.Wins, pro.Losses, pro.Rank
	case errors.Is(err, sql.ErrNoRows), errors.As(err, &pgErr) && pgErr.Code == "42703":
		// Account-only deployments have no Pro standings.
	default:
		gameError(w, http.StatusInternalServerError, "social_error")
		return
	}
	p.Tier = headtohead.League(p.Score)
	p.League = headtohead.LeagueName(p.Score)
	err = s.accounts.db.QueryRowContext(r.Context(), `
		SELECT wins, losses, rank FROM (
			SELECT p.handle, s.wins, s.losses,
			       row_number() OVER (ORDER BY `+headtohead.QuickPlayRankingOrder+`) AS rank`+
		headtohead.QuickPlayRankingFrom+`
		) ranked WHERE handle = $1`, p.Handle).Scan(&p.QuickPlay.Wins, &p.QuickPlay.Losses, &p.QuickPlay.Rank)
	switch {
	case err == nil, errors.Is(err, sql.ErrNoRows), errors.As(err, &pgErr) && pgErr.Code == "42P01":
		// Account-only deployments and accounts without a game have no Quick Play rank.
	default:
		gameError(w, http.StatusInternalServerError, "social_error")
		return
	}
	writeGameJSON(w, http.StatusOK, p)
}

type socialContact struct {
	Handle string `json:"handle"`
}

func (s socialHTTP) listContacts(w http.ResponseWriter, r *http.Request, ownerID string) {
	rows, err := s.accounts.db.QueryContext(r.Context(), `SELECT p.handle FROM player_contacts c
		JOIN players p ON p.id = c.contact_id WHERE c.owner_id = $1 ORDER BY p.handle`, ownerID)
	if err != nil {
		gameError(w, http.StatusInternalServerError, "social_error")
		return
	}
	defer rows.Close()
	v := struct {
		Contacts []socialContact `json:"contacts"`
	}{Contacts: []socialContact{}}
	for rows.Next() {
		var c socialContact
		if err := rows.Scan(&c.Handle); err != nil {
			gameError(w, http.StatusInternalServerError, "social_error")
			return
		}
		v.Contacts = append(v.Contacts, c)
	}
	if rows.Err() != nil {
		gameError(w, http.StatusInternalServerError, "social_error")
		return
	}
	writeGameJSON(w, http.StatusOK, v)
}

func (s socialHTTP) addContact(w http.ResponseWriter, r *http.Request, ownerID string) {
	ctx := r.Context()
	var contactID string
	err := s.accounts.db.QueryRowContext(ctx, `SELECT id FROM players WHERE handle = $1`, r.PathValue("handle")).Scan(&contactID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		gameError(w, http.StatusNotFound, "profile_not_found")
	case err != nil:
		gameError(w, http.StatusInternalServerError, "social_error")
	case contactID == ownerID:
		gameError(w, http.StatusBadRequest, "self_contact")
	default:
		if _, err := s.accounts.db.ExecContext(ctx, `INSERT INTO player_contacts (owner_id, contact_id)
			VALUES ($1,$2) ON CONFLICT DO NOTHING`, ownerID, contactID); err != nil {
			gameError(w, http.StatusInternalServerError, "social_error")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s socialHTTP) removeContact(w http.ResponseWriter, r *http.Request, ownerID string) {
	if _, err := s.accounts.db.ExecContext(r.Context(), `DELETE FROM player_contacts c USING players p
		WHERE c.owner_id = $1 AND c.contact_id = p.id AND p.handle = $2`, ownerID, r.PathValue("handle")); err != nil {
		gameError(w, http.StatusInternalServerError, "social_error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
