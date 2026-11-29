package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gioperalto/17-0/internal/accounts"
)

const accountCookie = "__Host-17-0-session"
const accountTimeout = 3 * time.Second

type accountHTTP struct {
	db    *sql.DB
	store *accounts.Store
}

func openAccounts(ctx context.Context, databaseURL string) (*accountHTTP, error) {
	store, err := accounts.Open(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	return &accountHTTP{db: store.DB, store: store}, nil
}

func (a *accountHTTP) close() {
	if a != nil {
		_ = a.db.Close()
	}
}

func sessionToken(r *http.Request) string {
	cookies := r.CookiesNamed(accountCookie)
	if len(cookies) != 1 {
		return ""
	}
	return cookies[0].Value
}

func (a *accountHTTP) current(r *http.Request) (string, bool) {
	id, unavailable := a.awardIdentity(r)
	return id, id != "" && !unavailable
}

// Preserve the distinction between logged out and a temporarily unavailable store.
func (a *accountHTTP) awardIdentity(r *http.Request) (string, bool) {
	if a == nil || sessionToken(r) == "" {
		return "", false
	}
	ctx, cancel := context.WithTimeout(r.Context(), accountTimeout)
	defer cancel()
	p, err := a.store.Current(ctx, sessionToken(r))
	return p.ID, err != nil && !errors.Is(err, accounts.ErrUnauthorized)
}

func setAccountCookie(w http.ResponseWriter, token string) {
	age := int(accounts.SessionLifetime.Seconds())
	if token == "" {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{Name: accountCookie, Value: token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: age})
}

func identityError(w http.ResponseWriter, err error) {
	if errors.Is(err, accounts.ErrUnauthorized) {
		gameError(w, http.StatusUnauthorized, "identity_required")
	} else {
		gameError(w, http.StatusServiceUnavailable, "identity_unavailable")
	}
}

func (a *accountHTTP) register(mux *http.ServeMux) {
	route := func(path, method string, handler http.HandlerFunc) {
		mux.HandleFunc("/api/identity/"+path, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != method {
				w.Header().Set("Allow", method)
				gameError(w, http.StatusMethodNotAllowed, "method_not_allowed")
				return
			}
			if !sameGameOrigin(r) {
				gameError(w, http.StatusForbidden, "cross_origin")
				return
			}
			if a == nil {
				identityError(w, nil)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), accountTimeout)
			defer cancel()
			handler(w, r.WithContext(ctx))
		})
	}
	route("create", http.MethodPost, a.create)
	route("recover", http.MethodPost, a.recover)
	route("recover/confirm", http.MethodPost, a.confirmRecovery)
	route("logout", http.MethodPost, a.logout)
	route("me", http.MethodGet, a.me)
	route("trophies", http.MethodGet, a.trophies)
	route("trophies/import", http.MethodPost, a.importTrophies)
}

func (a *accountHTTP) create(w http.ResponseWriter, r *http.Request) {
	var req *struct{}
	if !readGameJSON(w, r, &req) {
		return
	}
	if req == nil {
		gameError(w, http.StatusBadRequest, "invalid_json")
		return
	}
	if token := sessionToken(r); token != "" {
		_, err := a.store.Current(r.Context(), token)
		if err == nil {
			gameError(w, http.StatusConflict, "already_signed_in")
			return
		}
		if !errors.Is(err, accounts.ErrUnauthorized) {
			identityError(w, err)
			return
		}
	}
	c, err := a.store.Create(r.Context())
	if err != nil {
		var limit *accounts.SignupLimitError
		if errors.As(err, &limit) {
			w.Header().Set("Retry-After", strconv.Itoa(limit.RetryAfter))
			gameError(w, http.StatusTooManyRequests, "signup_limited")
			return
		}
		identityError(w, err)
		return
	}
	setAccountCookie(w, c.Session)
	writeGameJSON(w, http.StatusCreated, c)
}

func (a *accountHTTP) recover(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RecoveryCode string `json:"recovery_code"`
	}
	if !readGameJSON(w, r, &req) {
		return
	}
	c, err := a.store.Recover(r.Context(), req.RecoveryCode)
	if err != nil {
		identityError(w, err)
		return
	}
	setAccountCookie(w, c.Session)
	writeGameJSON(w, http.StatusOK, c)
}

func (a *accountHTTP) confirmRecovery(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RecoveryCode string `json:"recovery_code"`
	}
	if !readGameJSON(w, r, &req) {
		return
	}
	token := sessionToken(r)
	if err := a.store.ConfirmRecovery(r.Context(), token, req.RecoveryCode); err != nil {
		identityError(w, err)
		return
	}
	setAccountCookie(w, token)
	writeGameJSON(w, http.StatusOK, struct{}{})
}

func (a *accountHTTP) logout(w http.ResponseWriter, r *http.Request) {
	var req *struct{}
	if !readGameJSON(w, r, &req) {
		return
	}
	if req == nil {
		gameError(w, http.StatusBadRequest, "invalid_json")
		return
	}
	if err := a.store.Logout(r.Context(), sessionToken(r)); err != nil {
		identityError(w, err)
		return
	}
	setAccountCookie(w, "")
	writeGameJSON(w, http.StatusOK, struct{}{})
}

func (a *accountHTTP) me(w http.ResponseWriter, r *http.Request) {
	p, err := a.store.Current(r.Context(), sessionToken(r))
	if err != nil {
		identityError(w, err)
		return
	}
	writeGameJSON(w, http.StatusOK, p)
}

func (a *accountHTTP) trophies(w http.ResponseWriter, r *http.Request) {
	if handle := r.URL.Query().Get("handle"); handle != "" {
		p, err := a.store.Current(r.Context(), sessionToken(r))
		if err != nil {
			identityError(w, err)
			return
		}
		if p.Handle != handle {
			gameError(w, http.StatusConflict, "account_changed")
			return
		}
	}
	trophies, err := a.store.Trophies(r.Context(), sessionToken(r))
	if err != nil {
		identityError(w, err)
		return
	}
	writeGameJSON(w, http.StatusOK, trophies)
}

func accountAchievement(id string) bool {
	// Browser imports and signed solo results can only award solo IDs.
	for _, award := range soloAchievementCatalog {
		if award.ID == id {
			return true
		}
	}
	return false
}

func (a *accountHTTP) importTrophies(w http.ResponseWriter, r *http.Request) {
	p, err := a.store.Current(r.Context(), sessionToken(r))
	if err != nil {
		identityError(w, err)
		return
	}
	var req struct {
		Version int    `json:"version"`
		Handle  string `json:"handle,omitempty"`
		Earned  map[string]struct {
			Until int64  `json:"until"`
			URL   string `json:"url,omitempty"` // A share link does not prove ownership.
		} `json:"earned"`
		Theme   string `json:"theme,omitempty"` // Theme selection remains browser-local.
		Publish bool   `json:"publish,omitempty"`
	}
	if !readGameJSON(w, r, &req) {
		return
	}
	if req.Handle != "" && req.Handle != p.Handle {
		gameError(w, http.StatusConflict, "account_changed")
		return
	}
	if req.Version != 1 || req.Earned == nil || len(req.Earned) > 32 {
		gameError(w, http.StatusBadRequest, "invalid_trophy_backup")
		return
	}
	now := time.Now()
	ids := make([]string, 0, len(req.Earned))
	for id, award := range req.Earned {
		if accountAchievement(id) && award.Until > now.UnixMilli() && award.Until <= now.Add(7*24*time.Hour).UnixMilli() {
			ids = append(ids, id)
		}
	}
	if err := a.store.RecordTrophies(r.Context(), sessionToken(r), p.ID, ids, false, req.Publish); err != nil {
		identityError(w, err)
		return
	}
	a.trophies(w, r)
}

// persistAwards only takes server-derived trophies. playerID is the owner
// embedded in the authenticated draft state at start, never a client field.
// A different session cannot attach a completed draft to another account.
// Call after resolving the season queue so cached and synchronous awards follow
// the same path. Empty owner means the draft started anonymously.
func (a *accountHTTP) persistAwards(r *http.Request, playerID string, roster []achievement, results *gameResults) error {
	if a == nil || playerID == "" || sessionToken(r) == "" {
		return nil
	}
	var ids []string
	for _, award := range roster {
		if accountAchievement(award.ID) {
			ids = append(ids, award.ID)
		}
	}
	if results != nil {
		for _, award := range results.Achievements {
			if accountAchievement(award.ID) {
				ids = append(ids, award.ID)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(r.Context(), accountTimeout)
	defer cancel()
	return a.store.RecordTrophies(ctx, sessionToken(r), playerID, ids, true, false)
}
