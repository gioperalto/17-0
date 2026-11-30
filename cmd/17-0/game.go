package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/nfldata"
	"github.com/gioperalto/17-0/internal/simulation"
)

const (
	gameBodyLimit    = 8192
	gameTokenVersion = 2
	gameLifetime     = 24 * time.Hour
	gameNonceBytes   = 16
)

type gameAPI struct {
	accounts              *accountHTTP
	index                 *catalog.Index
	engine                *draft.Engine
	key                   [32]byte
	shareOrigin           string
	shareKey              shareKey
	queue                 *resultQueue
	syncSeasons           chan struct{}
	seasonContext         *catalog.SeasonContextIndex
	franchiseRatingInputs map[catalog.TeamKey]franchiseRatingInputs // immutable after startup
	// Configured only when the release has validated context and a win model.
	runSeason func(draft.State, [32]byte) (simulation.Season, error)
}

func newGameAPI(index *catalog.Index) (*gameAPI, error) {
	engine, err := draft.New(index, nil)
	if err != nil {
		return nil, err
	}
	api := &gameAPI{index: index, engine: engine, syncSeasons: make(chan struct{}, 8)}
	rand.Read(api.key[:])
	return api, nil
}

type gameState struct {
	Version      int         `json:"v"`
	Expires      int64       `json:"exp"`
	Mode         string      `json:"mode"`
	State        draft.State `json:"state"`
	SeasonNonce  string      `json:"season_nonce"`
	AwardOwner   string      `json:"award_owner,omitempty"`
	AwardSession string      `json:"award_session,omitempty"`
}

func (api *gameAPI) sign(payload string) []byte {
	mac := hmac.New(sha256.New, api.key[:])
	mac.Write([]byte(payload))
	return mac.Sum(nil)
}

// seasonSeed depends only on the authenticated draft nonce and server key.
// Its domain cannot collide with a base64url token payload.
func (api *gameAPI) seasonSeed(s gameState) [32]byte {
	return [32]byte(api.sign("17-0:season-seed:v1\x00" + s.SeasonNonce))
}

var tokenEncoding = base64.RawURLEncoding.Strict()

func (api *gameAPI) seal(s gameState) (string, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	payload := tokenEncoding.EncodeToString(raw)
	return payload + "." + tokenEncoding.EncodeToString(api.sign(payload)), nil
}

// Only state issued by this process reaches the engine on continuation.
func (api *gameAPI) open(token string) (gameState, bool) {
	var s gameState
	payload, tag, found := strings.Cut(token, ".")
	if !found || len(tag) != tokenEncoding.EncodedLen(sha256.Size) {
		return s, false
	}
	sig, err := tokenEncoding.DecodeString(tag)
	if err != nil || !hmac.Equal(sig, api.sign(payload)) {
		return s, false
	}
	raw, err := tokenEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(raw, &s) != nil {
		return s, false
	}
	nonce, err := tokenEncoding.DecodeString(s.SeasonNonce)
	return s, err == nil && len(nonce) == gameNonceBytes && len(s.SeasonNonce) == tokenEncoding.EncodedLen(gameNonceBytes) &&
		s.Version == gameTokenVersion && s.Expires > time.Now().Unix() && validGameMode(s.Mode)
}

func validGameMode(mode string) bool { return mode == "standard" || mode == "pro" }

type gamePair struct {
	Franchise string `json:"franchise"`
	Season    int    `json:"season"`
	Name      string `json:"name"`
}

func pair(k catalog.TeamKey) gamePair {
	return gamePair{k.Franchise, k.Season, nfldata.FranchiseDisplayName(k.Franchise)}
}

type gamePlayer struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Games      int      `json:"games"`
	Average    float64  `json:"average"`
	Floor      float64  `json:"floor"`
	Ceiling    float64  `json:"ceiling"`
	Rating     *float64 `json:"rating,omitempty"`
	Rank       int      `json:"rank,omitempty"`
	Fallback   bool     `json:"fallback,omitempty"`
	InjuryRisk string   `json:"injury_risk,omitempty"`
}

func player(c catalog.Candidate, role string, standard bool) gamePlayer {
	name := c.Name
	// Catalog validation reserves this prefix for team defenses. Don't rewrite
	// the names of individual players.
	if franchise, ok := strings.CutPrefix(c.ID, "D/ST:"); ok {
		name = nfldata.FranchiseDisplayName(franchise) + " D/ST"
	}
	var risk string
	if standard {
		severe, known := seasonReportEvidence(c.Injury)
		onset, ok := simulation.InjuryOnset(simulation.AvailabilityPlayer{Role: role, InjuryWeeks: severe, ReportedWeeks: known})
		if ok {
			risk = injuryRiskBand(onset)
		}
	}
	return gamePlayer{c.ID, name, c.Games, c.Average, c.Floor, c.Ceiling, c.Rating, c.OverallRank, c.Fallback, risk}
}

// These are game-display bands, not clinical categories.
func injuryRiskBand(onset float64) string {
	if onset < .013 {
		return "low"
	}
	if onset < .021 {
		return "moderate"
	}
	return "high"
}

type gamePick struct {
	Draw   gamePair   `json:"draw"`
	Player gamePlayer `json:"player"`
}

type gameSlot struct {
	Slot string    `json:"slot"`
	Pick *gamePick `json:"pick"`
}

type gameResponse struct {
	Mode              string                  `json:"mode"`
	Token             string                  `json:"token"`
	Franchise         gamePair                `json:"franchise"`
	Division          *gameDivision           `json:"division,omitempty"`
	Draw              *gamePair               `json:"draw"`
	Roster            []gameSlot              `json:"roster"`
	Complete          bool                    `json:"complete"`
	FranchiseLocked   bool                    `json:"franchise_locked"`
	Rerolls           map[string]bool         `json:"rerolls_used"`
	Previews          map[string][]gamePlayer `json:"previews,omitempty"`
	Leadership        *gameLeadership         `json:"leadership,omitempty"`
	FranchiseRatings  *gameFranchiseRatings   `json:"franchise_ratings,omitempty"`
	Results           *gameResults            `json:"results,omitempty"`
	SeasonQueue       *seasonQueueStatus      `json:"season_queue,omitempty"`
	Achievements      []achievement           `json:"achievements,omitempty"`
	AccountTrophySave string                  `json:"account_trophy_save,omitempty"`
}

type gameResults struct {
	Wins         int                 `json:"wins"`
	Losses       int                 `json:"losses"`
	Recap        string              `json:"recap"`
	Timeline     []gameTimelineEntry `json:"timeline"`
	Grade        string              `json:"grade"`
	GradeTone    string              `json:"grade_tone"`
	Share        *resultShare        `json:"share,omitempty"`
	Achievements []achievement       `json:"achievements,omitempty"`
}

var gameSlots = [...]struct {
	slot       draft.Slot
	name, role string
}{
	{draft.QB, "QB", "QB"}, {draft.RB, "RB", "RB"}, {draft.WR1, "WR1", "WR"}, {draft.WR2, "WR2", "WR"},
	{draft.TE, "TE", "TE"}, {draft.DST, "D/ST", "D/ST"}, {draft.K, "K", "K"},
}

var gameControls = map[string]draft.RerollControl{
	"franchise_team": draft.FranchiseTeam, "franchise_year": draft.FranchiseYear,
	"player_team": draft.PlayerTeam, "player_year": draft.PlayerYear,
}

func (api *gameAPI) view(s gameState) (gameResponse, error) {
	token, err := api.seal(s)
	d := s.State
	v := gameResponse{Mode: s.Mode, Token: token, Franchise: pair(d.Franchise), Complete: d.Complete(), FranchiseLocked: d.FranchiseLocked(), Rerolls: make(map[string]bool, len(gameControls))}
	if err != nil {
		return v, err
	}
	for name, control := range gameControls {
		v.Rerolls[name] = d.Rerolls.Used(control)
	}
	if !v.Complete {
		p := pair(d.Draw)
		v.Draw = &p
	}
	v.Division = api.division(d.Franchise, s.Mode == "standard" || v.Complete)
	if s.Mode == "standard" || v.Complete {
		if api.seasonContext != nil {
			if row, ok := api.seasonContext.Lookup(d.Franchise); ok {
				v.Leadership = leadershipView(d.Franchise, row.Leadership)
			}
		}
		v.FranchiseRatings = api.franchiseRatings(d.Franchise)
	}
	taken := map[string]bool{}
	for _, p := range d.Roster {
		taken[p.ID] = true
	}
	if s.Mode == "standard" && !v.Complete {
		v.Previews = make(map[string][]gamePlayer)
	}
	for _, slot := range gameSlots {
		entry := gameSlot{Slot: slot.name}
		if p := d.Roster[slot.slot]; p.ID != "" {
			for _, c := range api.index.Candidates(p.Draw, slot.role) {
				if c.ID == p.ID {
					entry.Pick = &gamePick{pair(p.Draw), player(c, slot.role, s.Mode == "standard")}
					break
				}
			}
			if entry.Pick == nil {
				return v, errors.New("missing selected candidate")
			}
		} else if v.Previews != nil {
			options := []gamePlayer{}
			for _, c := range api.index.Candidates(d.Draw, slot.role) {
				if !taken[c.ID] {
					options = append(options, player(c, slot.role, true))
				}
			}
			v.Previews[slot.name] = options
		}
		v.Roster = append(v.Roster, entry)
	}
	v.Achievements = signAchievements(api.shareKey, api.shareOrigin, rosterAchievements(s, v.Roster))
	return v, nil
}

func (api *gameAPI) makeSeasonResults(s gameState, roster []gameSlot) *gameResults {
	season, err := api.runSeason(s.State, api.seasonSeed(s))
	if err != nil {
		log.Print("season results unavailable: simulator failed")
		return nil
	}
	if season.Wins < 0 || season.Wins > simulation.Games || season.Losses != simulation.Games-season.Wins ||
		season.FirstLoss < 0 || season.FirstLoss > simulation.Games || (season.FirstLoss == 0) != (season.Losses == 0) {
		log.Print("season results unavailable: invalid simulated season")
		return nil
	}
	names := make(map[string]string, len(roster))
	for _, slot := range roster {
		names[slot.Pick.Player.ID] = slot.Pick.Player.Name
	}
	result := &gameResults{Wins: season.Wins, Losses: season.Losses, Timeline: seasonTimeline(season, names)}
	result.Grade, result.GradeTone = resultGrade(season.Wins)
	result.Recap = seasonRecap(result.Grade, season, names)
	result.Share = makeResultShare(api.shareKey, api.shareOrigin, s.Mode, season.Wins, time.Now())
	result.Achievements = signAchievements(api.shareKey, api.shareOrigin, seasonAchievements(s.Mode, season))
	return result
}

func writeGameJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func gameError(w http.ResponseWriter, status int, code string) {
	writeGameJSON(w, status, struct {
		Error string `json:"error"`
	}{code})
}

func readGameJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		gameError(w, http.StatusUnsupportedMediaType, "json_required")
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, gameBodyLimit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			gameError(w, http.StatusRequestEntityTooLarge, "body_too_large")
		} else {
			gameError(w, http.StatusBadRequest, "invalid_json")
		}
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil || dec.Decode(new(any)) != io.EOF {
		gameError(w, http.StatusBadRequest, "invalid_json")
		return false
	}
	return true
}

func (api *gameAPI) awardOwner(nonce, id string) string {
	return tokenEncoding.EncodeToString(api.sign("17-0:solo-award-owner:v1\x00" + nonce + "\x00" + id))
}

func (api *gameAPI) awardSession(nonce, token string) string {
	return tokenEncoding.EncodeToString(api.sign("17-0:solo-award-session:v1\x00" + nonce + "\x00" + token))
}

func (api *gameAPI) respond(w http.ResponseWriter, r *http.Request, s gameState) {
	v, err := api.view(s)
	if err != nil {
		gameError(w, http.StatusInternalServerError, "draft_error")
		return
	}
	if v.Complete && api.runSeason != nil {
		roster := v.Roster
		work := func() *gameResults { return api.makeSeasonResults(s, roster) }
		handled := false
		if api.queue != nil {
			id := tokenEncoding.EncodeToString(api.sign("17-0:season-work:v1\x00" + v.Token))
			var busy bool
			v.SeasonQueue, v.Results, handled, busy = api.queue.resolve(r.Context(), id, api.queuePriority(roster, s.State.Franchise), work)
			if busy {
				gameError(w, http.StatusServiceUnavailable, "season_busy")
				return
			}
		}
		if !handled {
			select {
			case api.syncSeasons <- struct{}{}:
				defer func() { <-api.syncSeasons }()
				v.Results = work()
			default:
				gameError(w, http.StatusServiceUnavailable, "season_busy")
				return
			}
		}
	}
	if (s.AwardOwner != "" || s.AwardSession != "") && (len(v.Achievements) > 0 || (v.Results != nil && len(v.Results.Achievements) > 0)) {
		v.AccountTrophySave = "retry"
		id, _ := api.accounts.awardIdentity(r)
		ownerMatches := s.AwardOwner != "" && hmac.Equal([]byte(s.AwardOwner), []byte(api.awardOwner(s.SeasonNonce, id)))
		sessionMatches := s.AwardSession != "" && hmac.Equal([]byte(s.AwardSession), []byte(api.awardSession(s.SeasonNonce, sessionToken(r))))
		if id != "" && (ownerMatches || sessionMatches) {
			if err := api.accounts.persistAwards(r, id, v.Achievements, v.Results); err != nil {
				slog.Warn("solo trophies could not be saved to account")
			} else {
				v.AccountTrophySave = "saved"
			}
		}
	}
	writeGameJSON(w, http.StatusOK, v)
}

func (api *gameAPI) results(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !readGameJSON(w, r, &req) {
		return
	}
	s, ok := api.open(req.Token)
	if !ok {
		gameError(w, http.StatusBadRequest, "invalid_token")
		return
	}
	if !s.State.Complete() {
		gameError(w, http.StatusConflict, "draft_incomplete")
		return
	}
	api.respond(w, r, s)
}

func (api *gameAPI) start(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode string `json:"mode"`
	}
	if !readGameJSON(w, r, &req) {
		return
	}
	if !validGameMode(req.Mode) {
		gameError(w, http.StatusBadRequest, "invalid_mode")
		return
	}
	d, err := api.engine.Start()
	if err != nil {
		gameError(w, http.StatusServiceUnavailable, "draft_unavailable")
		return
	}
	var nonce [gameNonceBytes]byte
	rand.Read(nonce[:])
	s := gameState{
		Version: gameTokenVersion, Expires: time.Now().Add(gameLifetime).Unix(), Mode: req.Mode,
		State: d, SeasonNonce: tokenEncoding.EncodeToString(nonce[:]),
	}
	if id, unavailable := api.accounts.awardIdentity(r); id != "" {
		s.AwardOwner = api.awardOwner(s.SeasonNonce, id)
	} else if unavailable {
		// If account lookup failed, only the exact original session may attach awards.
		s.AwardSession = api.awardSession(s.SeasonNonce, sessionToken(r))
	}
	api.respond(w, r, s)
}

func (api *gameAPI) advance(w http.ResponseWriter, r *http.Request, token string, apply func(gameState) (draft.State, string, int)) {
	s, ok := api.open(token)
	if !ok {
		gameError(w, http.StatusBadRequest, "invalid_token")
		return
	}
	if s.State.Complete() {
		gameError(w, http.StatusConflict, "draft_complete")
		return
	}
	next, code, status := apply(s)
	if code != "" {
		gameError(w, status, code)
		return
	}
	s.State = next
	api.respond(w, r, s)
}

func (api *gameAPI) pick(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string  `json:"token"`
		Slot     string  `json:"slot"`
		PlayerID *string `json:"player_id"`
	}
	if !readGameJSON(w, r, &req) {
		return
	}
	api.advance(w, r, req.Token, func(state gameState) (draft.State, string, int) {
		s := state.State
		if req.PlayerID != nil && state.Mode != "standard" {
			return s, "player_choice_unavailable", http.StatusBadRequest
		}
		for _, slot := range gameSlots {
			if slot.name == req.Slot {
				var next draft.State
				var err error
				if req.PlayerID == nil {
					next, err = api.engine.Pick(s, slot.slot)
				} else {
					next, err = api.engine.PickPlayer(s, slot.slot, *req.PlayerID)
				}
				if err != nil {
					return s, "pick_unavailable", http.StatusConflict
				}
				return next, "", http.StatusOK
			}
		}
		return s, "invalid_slot", http.StatusBadRequest
	})
}

func (api *gameAPI) reroll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token   string `json:"token"`
		Control string `json:"control"`
	}
	if !readGameJSON(w, r, &req) {
		return
	}
	api.advance(w, r, req.Token, func(state gameState) (draft.State, string, int) {
		s := state.State
		control, ok := gameControls[req.Control]
		if !ok {
			return s, "invalid_control", http.StatusBadRequest
		}
		next, err := api.engine.Reroll(s, control)
		switch {
		case err == nil:
			return next, "", http.StatusOK
		case errors.Is(err, draft.ErrRerollUsed):
			return s, "reroll_used", http.StatusConflict
		case errors.Is(err, draft.ErrFranchiseLocked):
			return s, "franchise_locked", http.StatusConflict
		case errors.Is(err, draft.ErrNoRerollAlternative):
			return s, "no_reroll_alternative", http.StatusConflict
		default:
			return s, "draft_error", http.StatusInternalServerError
		}
	})
}

func sameGameOrigin(r *http.Request) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	if site != "" && site != "same-origin" && site != "none" {
		return false
	}
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return true // CLI clients need not send browser metadata.
	}
	if len(origins) != 1 {
		return false
	}
	if r.TLS != nil {
		return origins[0] == "https://"+r.Host
	}
	// A TLS-terminating proxy preserves Host. For an HTTPS origin on a
	// plaintext upstream, require the browser's same-origin assertion;
	// don't infer scheme from client-supplied forwarding headers.
	return origins[0] == "http://"+r.Host || (site == "same-origin" && origins[0] == "https://"+r.Host)
}

func registerGame(mux *http.ServeMux, api *gameAPI) {
	for path, handler := range map[string]http.HandlerFunc{
		"/api/draft/start":   api.start,
		"/api/draft/pick":    api.pick,
		"/api/draft/reroll":  api.reroll,
		"/api/draft/results": api.results,
	} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				w.Header().Set("Allow", http.MethodPost)
				gameError(w, http.StatusMethodNotAllowed, "method_not_allowed")
				return
			}
			if !sameGameOrigin(r) {
				gameError(w, http.StatusForbidden, "cross_origin")
				return
			}
			if api == nil {
				gameError(w, http.StatusServiceUnavailable, "draft_unavailable")
				return
			}
			handler(w, r)
		})
	}
}
