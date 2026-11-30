package main

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/headtohead"
)

// Activate only after the rollback target understands reroll-bearing match state.
const releaseH2HRerollsEnabled = false

type h2hAPI struct {
	accounts         *accountHTTP
	store            *headtohead.Store
	catalog          *catalog.Index
	presentation     *gameAPI // optional solo display data, configured before serving
	ingress          *resultQueue
	requireIngress   bool
	presenceContext  context.Context
	rerollsEnabled   bool
	allowLegacyQueue bool // legacy test fixtures only; the public live queue is Pro Arena
	quickPlayEnabled bool
}

func newH2H(ctx context.Context, accounts *accountHTTP, index *catalog.Index) (*h2hAPI, error) {
	if accounts == nil || index == nil {
		return nil, errors.New("H2H requires accounts and a loaded catalog")
	}
	store, err := headtohead.Open(ctx, accounts.db, index)
	if err != nil {
		return nil, err
	}
	return &h2hAPI{accounts: accounts, store: store, catalog: index, rerollsEnabled: releaseH2HRerollsEnabled}, nil
}

func (api *h2hAPI) run(ctx context.Context) {
	if api == nil {
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		sweep, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := api.store.AdvanceExpired(sweep)
		cancel()
		if err != nil && ctx.Err() == nil {
			slog.Error("H2H deadline sweep failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (api *h2hAPI) createUnrankedMatch(ctx context.Context, tx *sql.Tx, a, b string) (string, error) {
	if api == nil {
		return "", errSocialMatchUnavailable
	}
	id, err := api.store.CreateChallenge(ctx, tx, a, b)
	if errors.Is(err, headtohead.ErrBusy) {
		return "", fmt.Errorf("%w: %w", errSocialMatchUnavailable, err)
	}
	return id, err
}

type h2hDraftView struct {
	Franchise        gamePair                `json:"franchise"`
	Draw             *gamePair               `json:"draw"`
	Roster           []gameSlot              `json:"roster"`
	Choices          map[string][]gamePlayer `json:"choices"`
	EligibleSlots    *[]string               `json:"eligible_slots,omitempty"`
	Revision         int                     `json:"revision"`
	FranchiseLocked  *bool                   `json:"franchise_locked,omitempty"`
	Rerolls          map[string]bool         `json:"rerolls_used,omitempty"`
	Division         *gameDivision           `json:"division,omitempty"`
	Leadership       *gameLeadership         `json:"leadership,omitempty"`
	FranchiseRatings *gameFranchiseRatings   `json:"franchise_ratings,omitempty"`
}

type h2hMatchView struct {
	ID            string          `json:"id"`
	Status        string          `json:"status"`
	Ranked        bool            `json:"ranked"`
	Mode          headtohead.Mode `json:"mode"`
	Deadline      time.Time       `json:"deadline,omitzero"`
	Opponent      string          `json:"opponent"`
	OpponentReady bool            `json:"opponent_ready"`
	Draft         h2hDraftView    `json:"draft"`
	Result        *h2hResultView  `json:"result,omitempty"`
}

type h2hResultView struct {
	Winner            string     `json:"winner"`
	WinProbability    float64    `json:"win_probability"`
	OpponentFranchise gamePair   `json:"opponent_franchise"`
	OpponentRoster    []gameSlot `json:"opponent_roster"`
	ScoreBefore       *int       `json:"score_before,omitempty"`
	ScoreAfter        *int       `json:"score_after,omitempty"`
	LeagueBefore      string     `json:"league_before,omitempty"`
	LeagueAfter       string     `json:"league_after,omitempty"`
}

func (api *h2hAPI) roster(d draft.State, standard bool) []gameSlot {
	out := make([]gameSlot, len(headtohead.Slots))
	for slot, name := range headtohead.Slots {
		out[slot].Slot = name
		p := d.Roster[slot]
		role := headtohead.Role(slot)
		if p.ID != "" {
			c, ok := headtohead.Candidate(api.catalog, p.Draw, role, p.ID)
			if !ok {
				c = catalog.Candidate{ID: p.ID, Name: p.ID}
			}
			out[slot].Pick = &gamePick{Draw: pair(p.Draw), Player: player(c, role, standard && ok)}
		}
	}
	return out
}

func (api *h2hAPI) view(v headtohead.View) h2hMatchView {
	standard, complete := v.Mode == headtohead.Standard, v.Draft.Complete()
	d := h2hDraftView{Franchise: pair(v.Draft.Franchise), Roster: api.roster(v.Draft, standard), Choices: map[string][]gamePlayer{}, Revision: v.Revision}
	if api.rerollsEnabled {
		locked := v.Draft.FranchiseLocked()
		d.FranchiseLocked = &locked
		d.Rerolls = make(map[string]bool, len(gameControls))
		for name, control := range gameControls {
			d.Rerolls[name] = v.Draft.Rerolls.Used(control)
		}
	}
	presentation := api.presentation
	if presentation == nil {
		presentation = &gameAPI{}
	}
	d.Division = presentation.division(v.Draft.Franchise, standard || complete)
	if standard || complete {
		if presentation.seasonContext != nil {
			if row, ok := presentation.seasonContext.Lookup(v.Draft.Franchise); ok {
				d.Leadership = leadershipView(v.Draft.Franchise, row.Leadership)
			}
		}
		d.FranchiseRatings = presentation.franchiseRatings(v.Draft.Franchise)
	}
	if v.Mode == headtohead.Pro {
		slots := []string{}
		d.EligibleSlots = &slots
	}
	if !complete {
		draw := pair(v.Draft.Draw)
		d.Draw = &draw
		for slot, name := range headtohead.Slots {
			if v.Draft.Roster[slot].ID != "" {
				continue
			}
			role := headtohead.Role(slot)
			for _, c := range api.catalog.Candidates(v.Draft.Draw, role) {
				if c.ID == "" || slices.ContainsFunc(v.Draft.Roster[:], func(p draft.Selection) bool { return p.ID == c.ID }) {
					continue
				}
				if d.EligibleSlots != nil {
					*d.EligibleSlots = append(*d.EligibleSlots, name)
					break
				}
				d.Choices[name] = append(d.Choices[name], player(c, role, standard))
			}
		}
	}
	out := h2hMatchView{ID: v.ID, Status: "drafting", Ranked: v.Ranked, Mode: v.Mode, Deadline: v.Deadline, Opponent: v.Opponent, OpponentReady: v.OpponentReady, Draft: d}
	if v.Result != nil {
		out.Status = "settled"
		out.Result = &h2hResultView{Winner: v.Result.Winner, WinProbability: v.Result.WinProbability, OpponentFranchise: pair(v.Result.OpponentDraft.Franchise), OpponentRoster: api.roster(v.Result.OpponentDraft, standard), ScoreBefore: v.Result.ScoreBefore, ScoreAfter: v.Result.ScoreAfter}
		if out.Result.ScoreBefore != nil && out.Result.ScoreAfter != nil {
			out.Result.LeagueBefore = headtohead.LeagueName(*out.Result.ScoreBefore)
			out.Result.LeagueAfter = headtohead.LeagueName(*out.Result.ScoreAfter)
		}
	}
	return out
}

func registerH2H(mux *http.ServeMux, api *h2hAPI) {
	mux.HandleFunc("GET /api/h2h/leaderboard", api.leaderboard)
	wrap := func(action func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead && !sameGameOrigin(r) {
				gameError(w, 403, "cross_origin")
				return
			}
			if api == nil {
				gameError(w, 503, "h2h_unavailable")
				return
			}
			id, ok := api.accounts.current(r)
			if !ok {
				gameError(w, 401, "authentication_required")
				return
			}
			action(w, r, id)
		}
	}
	mux.HandleFunc("GET /api/h2h/queue", wrap(api.queue))
	mux.HandleFunc("POST /api/h2h/queue", wrap(api.queue))
	mux.HandleFunc("PUT /api/h2h/queue", wrap(api.queue))
	mux.HandleFunc("DELETE /api/h2h/queue", wrap(api.queue))
	mux.HandleFunc("GET /api/h2h/matches/{id}", wrap(api.match))
	mux.HandleFunc("POST /api/h2h/matches/{id}/pick", wrap(api.match))
	if api != nil && api.rerollsEnabled {
		mux.HandleFunc("POST /api/h2h/matches/{id}/reroll", wrap(api.match))
	}
}

func (api *h2hAPI) queue(w http.ResponseWriter, r *http.Request, id string) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	mode := headtohead.Pro
	if api.allowLegacyQueue {
		mode = headtohead.Standard
	}
	if modes, present := query["mode"]; present {
		if len(modes) != 1 {
			gameError(w, 400, "invalid_mode")
			return
		}
		mode = headtohead.Mode(modes[0])
	}
	if err != nil || !mode.Valid() {
		gameError(w, 400, "invalid_mode")
		return
	}
	if !api.allowLegacyQueue && mode == headtohead.Standard && (r.Method == http.MethodPost || r.Method == http.MethodPut) {
		gameError(w, http.StatusGone, "use_quickplay")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var status headtohead.QueueStatus
	switch r.Method {
	case http.MethodPost:
		if !api.admitMatchmaking(ctx, func() { status, err = api.store.Join(ctx, id, mode) }) {
			matchmakingBusy(w)
			return
		}
	case http.MethodPut:
		status, err = api.store.Renew(ctx, id, mode)
	case http.MethodDelete:
		status, err = api.store.Cancel(ctx, id, mode)
	default:
		status, err = api.store.Queue(ctx, id, mode)
	}
	if err != nil {
		writeH2HError(w, err)
		return
	}
	writeGameJSON(w, 200, status)
}

func (api *h2hAPI) match(w http.ResponseWriter, r *http.Request, id string) {
	matchID := r.PathValue("id")
	if len(matchID) != 32 {
		writeH2HError(w, headtohead.ErrMissing)
		return
	}
	if _, err := hex.DecodeString(matchID); err != nil {
		writeH2HError(w, headtohead.ErrMissing)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var view headtohead.View
	var err error
	switch r.Pattern {
	case "POST /api/h2h/matches/{id}/reroll":
		var command struct {
			Revision *int   `json:"revision"`
			Control  string `json:"control"`
		}
		if !readGameJSON(w, r, &command) {
			return
		}
		control, ok := gameControls[command.Control]
		if !ok {
			gameError(w, 400, "invalid_control")
			return
		}
		if command.Revision == nil {
			gameError(w, 400, "invalid_reroll")
			return
		}
		view, err = api.store.Reroll(ctx, matchID, id, headtohead.Reroll{Revision: *command.Revision, Control: control})
	case "POST /api/h2h/matches/{id}/pick":
		var command struct {
			Revision *int   `json:"revision"`
			Slot     string `json:"slot"`
			PlayerID string `json:"player_id"`
		}
		if !readGameJSON(w, r, &command) {
			return
		}
		if command.Revision == nil || command.Slot == "" {
			gameError(w, 400, "invalid_pick")
			return
		}
		view, err = api.store.Match(ctx, matchID, id, &headtohead.Pick{Revision: *command.Revision, Slot: command.Slot, PlayerID: command.PlayerID})
	default:
		view, err = api.store.Match(ctx, matchID, id, nil)
	}
	if err != nil {
		writeH2HError(w, err)
		return
	}
	writeGameJSON(w, 200, api.view(view))
}

func writeH2HError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, headtohead.ErrMissing):
		gameError(w, 404, "match_not_found")
	case errors.Is(err, headtohead.ErrPick):
		gameError(w, 422, "ineligible_pick")
	case errors.Is(err, headtohead.ErrConflict):
		gameError(w, 409, "draft_revision_conflict")
	case errors.Is(err, headtohead.ErrDraftComplete):
		gameError(w, 409, "draft_complete")
	case errors.Is(err, draft.ErrRerollUsed):
		gameError(w, 409, "reroll_used")
	case errors.Is(err, draft.ErrFranchiseLocked):
		gameError(w, 409, "franchise_locked")
	case errors.Is(err, draft.ErrNoRerollAlternative):
		gameError(w, 409, "no_reroll_alternative")
	default:
		slog.Error("H2H request failed", "error", err)
		gameError(w, 503, "h2h_unavailable")
	}
}
