package main

import (
	"context"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/headtohead"
)

func registerQuickPlay(mux *http.ServeMux, api *h2hAPI) {
	mux.HandleFunc("GET /api/quickplay/match", api.quickPlay)
	mux.HandleFunc("GET /api/quickplay/match/status", api.quickPlay)
	mux.HandleFunc("POST /api/quickplay/match/pick", api.quickPlay)
	mux.HandleFunc("POST /api/quickplay/match/reroll", api.quickPlay)
	mux.HandleFunc("POST /api/quickplay/match/abandon", api.quickPlay)
}

func (api *h2hAPI) quickPlay(w http.ResponseWriter, r *http.Request) {
	if !sameGameOrigin(r) {
		gameError(w, 403, "cross_origin")
		return
	}
	if r.Method == http.MethodHead {
		w.Header().Set("Allow", http.MethodGet)
		gameError(w, 405, "method_not_allowed")
		return
	}
	if api == nil || !api.quickPlayEnabled {
		gameError(w, 503, "quickplay_unavailable")
		return
	}
	player, unavailable := api.accounts.awardIdentity(r)
	if unavailable {
		gameError(w, 503, "quickplay_unavailable")
		return
	}
	if player == "" {
		gameError(w, 401, "authentication_required")
		return
	}
	var cmd *headtohead.QuickPlayCommand
	switch r.Pattern {
	case "POST /api/quickplay/match/pick":
		var input struct {
			Token    string `json:"token"`
			Revision *int   `json:"revision"`
			Slot     string `json:"slot"`
			PlayerID string `json:"player_id"`
		}
		if !readGameJSON(w, r, &input) {
			return
		}
		if input.Revision == nil || *input.Revision < 0 || input.Slot == "" {
			gameError(w, 400, "invalid_pick")
			return
		}
		cmd = &headtohead.QuickPlayCommand{Token: input.Token, Pick: headtohead.Pick{Revision: *input.Revision, Slot: input.Slot, PlayerID: input.PlayerID}}
	case "POST /api/quickplay/match/reroll":
		var input struct {
			Token    string `json:"token"`
			Revision *int   `json:"revision"`
			Control  string `json:"control"`
		}
		if !readGameJSON(w, r, &input) {
			return
		}
		control, ok := gameControls[input.Control]
		if !ok {
			gameError(w, 400, "invalid_control")
			return
		}
		if input.Revision == nil || *input.Revision < 0 {
			gameError(w, 400, "invalid_reroll")
			return
		}
		cmd = &headtohead.QuickPlayCommand{Token: input.Token, IsReroll: true, Reroll: headtohead.Reroll{Revision: *input.Revision, Control: control}}
	case "POST /api/quickplay/match/abandon":
		var input struct {
			Token string `json:"token"`
		}
		if !readGameJSON(w, r, &input) {
			return
		}
		cmd = &headtohead.QuickPlayCommand{Token: input.Token, Abandon: true}
	}
	if cmd != nil {
		if _, err := hex.DecodeString(cmd.Token); len(cmd.Token) != 64 || err != nil {
			gameError(w, 400, "invalid_token")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var v headtohead.QuickPlayView
	var err error
	if r.Pattern == "GET /api/quickplay/match/status" {
		v, err = api.store.QuickPlayStatus(ctx, player)
	} else {
		v, err = api.store.QuickPlay(ctx, player, cmd)
	}
	if err != nil {
		writeQuickPlayError(w, err)
		return
	}
	if cmd != nil && cmd.Abandon {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if v.ID == "" {
		writeGameJSON(w, 200, struct {
			Status string `json:"status"`
		}{"idle"})
		return
	}
	// Quick Play has Standard's visible candidates and always enables the draft
	// engine's rerolls, independent of the live H2H rollout flag.
	projector := h2hAPI{catalog: api.catalog, presentation: api.presentation, rerollsEnabled: true}
	view := projector.view(v.View)
	view.Mode = "quickplay"
	writeGameJSON(w, 200, struct {
		h2hMatchView
		Token       string `json:"token"`
		WaitSeconds int    `json:"wait_seconds"`
	}{view, v.Token, 0})
}

func writeQuickPlayError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, headtohead.ErrConflict), errors.Is(err, headtohead.ErrDraftComplete), errors.Is(err, headtohead.ErrPick), errors.Is(err, draft.ErrRerollUsed), errors.Is(err, draft.ErrFranchiseLocked), errors.Is(err, draft.ErrNoRerollAlternative):
		writeH2HError(w, err)
	default:
		slog.Error("Quick Play request failed", "error", err)
		gameError(w, 503, "quickplay_unavailable")
	}
}
