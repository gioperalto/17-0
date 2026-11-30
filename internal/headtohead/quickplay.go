package headtohead

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	randv2 "math/rand/v2"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
)

const recentRosterLimit = 100

// InitQuickPlay is additive and independent of the live H2H schema version.
func (s *Store) InitQuickPlay(ctx context.Context) error {
	return transact(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(170, 21003)`); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS quickplay_drafts (
 player_id text PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
 state jsonb NOT NULL
);
CREATE TABLE IF NOT EXISTS recent_rosters (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 player_id text NOT NULL REFERENCES players(id) ON DELETE CASCADE,
 roster jsonb NOT NULL
);
CREATE TABLE IF NOT EXISTS quickplay_standings (
 player_id text PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
 wins integer NOT NULL CHECK (wins >= 0),
 losses integer NOT NULL CHECK (losses >= 0),
 CHECK (wins > 0 OR losses > 0)
);`)
		return err
	})
}

// Recent rosters contain only the franchise and seven selections. No current
// draw, reroll budgets, match result, opponent, token or session data is copied.
type rosterSnapshot struct {
	Franchise catalog.TeamKey
	Roster    [len(Slots)]draft.Selection
}

// quickPlayState is private to Quick Play and never serialized over HTTP.
type quickPlayState struct {
	ID           string
	Token        string
	Commands     []QuickPlayCommand
	Game         matchState
	Opponent     string
	OpponentOdds float64
}

type QuickPlayCommand struct {
	Token    string
	Pick     Pick
	Reroll   Reroll
	IsReroll bool // zero is a valid reroll control (FranchiseTeam)
	Abandon  bool
}

type QuickPlayView struct {
	View
	Token string
}

func newQuickPlayToken() string {
	var nonce [32]byte
	rand.Read(nonce[:])
	return hex.EncodeToString(nonce[:])
}

// QuickPlay serializes starts and commands for an account across instances.
// The retained latest draft bounds abandoned state to one row per account.
func (s *Store) QuickPlay(ctx context.Context, player string, cmd *QuickPlayCommand) (out QuickPlayView, err error) {
	err = transact(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(171,hashtext($1))`, player); err != nil {
			return err
		}
		var raw []byte
		loadErr := tx.QueryRowContext(ctx, `SELECT state FROM quickplay_drafts WHERE player_id=$1`, player).Scan(&raw)
		var state quickPlayState
		switch {
		case loadErr == nil:
			if err := json.Unmarshal(raw, &state); err != nil {
				return err
			}
		case !errors.Is(loadErr, sql.ErrNoRows):
			return loadErr
		}
		if cmd != nil && cmd.Abandon {
			if state.ID == "" {
				return nil // an immediate retry after successful deletion
			}
			if cmd.Token != state.Token {
				return ErrConflict // never delete a newer draft or revision
			}
			if state.Game.Outcome != nil {
				return nil // retain the final pick's replay receipt
			}
			_, err := tx.ExecContext(ctx, `DELETE FROM quickplay_drafts WHERE player_id=$1`, player)
			return err
		}
		changed := false
		if cmd == nil {
			if state.ID == "" || state.Game.Outcome != nil {
				next, err := s.startQuickPlay(ctx, tx, player)
				if err != nil {
					return err
				}
				state, changed = next, true
			}
		} else if cmd.Token != state.Token || state.Token == "" {
			// Only an exact, previously committed command may reuse a rotated token.
			replay := false
			for _, prior := range state.Commands {
				if prior == *cmd {
					replay = true
					break
				}
			}
			if !replay {
				return ErrConflict
			}
		} else {
			if state.Game.Outcome != nil {
				return ErrDraftComplete
			}
			m := match{mode: Standard, matchState: state.Game}
			// A valid token alone cannot authorize an outdated revision.
			revision := cmd.Pick.Revision
			if cmd.IsReroll {
				revision = cmd.Reroll.Revision
			}
			if revision != m.revision(0) {
				return ErrConflict
			}
			var err error
			if cmd.IsReroll {
				changed, err = s.applyReroll(&m, 0, cmd.Reroll)
			} else {
				changed, err = s.applyPick(&m, 0, cmd.Pick)
			}
			if err != nil {
				return err
			}
			state.Game = m.matchState
			state.Commands = append(state.Commands, *cmd)
			state.Token = newQuickPlayToken()
			if m.Drafts[0].Complete() {
				odds, err := s.neutralLogOdds(m.Drafts[0])
				if err != nil {
					return err
				}
				chance := 1 / (1 + math.Exp(state.OpponentOdds-odds))
				winner := 0
				if randv2.New(randv2.NewChaCha8(derive(m.Seed, 2, 0))).Float64() >= chance {
					winner = 1
				}
				state.Game.Outcome = &outcome{Chance: chance, Winner: winner}
				if err := saveRecentRoster(ctx, tx, player, m.Drafts[0]); err != nil {
					return err
				}
				if err := settleQuickPlayStanding(ctx, tx, player, winner == 0); err != nil {
					return err
				}
			}
		}
		if changed {
			data, err := json.Marshal(state)
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `INSERT INTO quickplay_drafts(player_id,state) VALUES($1,$2) ON CONFLICT(player_id) DO UPDATE SET state=excluded.state`, player, data); err != nil {
				return err
			}
		}
		// Don't expose the player's handle or any information identifying the owner
		// of a saved roster; the common projection reveals its picks only on result.
		out = state.view()
		return nil
	})
	return out, err
}

func settleQuickPlayStanding(ctx context.Context, tx *sql.Tx, player string, won bool) error {
	// Final picks already hold the global recent-roster lock through commit.
	// This serializes the standings write and placement across accounts too.
	if _, err := tx.ExecContext(ctx, `INSERT INTO quickplay_standings(player_id,wins,losses)
		VALUES ($1,$2::boolean::integer,(NOT $2::boolean)::integer)
		ON CONFLICT(player_id) DO UPDATE SET wins=quickplay_standings.wins+excluded.wins,
		losses=quickplay_standings.losses+excluded.losses`, player, won); err != nil {
		return err
	}
	var first string
	if err := tx.QueryRowContext(ctx, `SELECT s.player_id`+QuickPlayRankingFrom+`
		ORDER BY `+QuickPlayRankingOrder+` LIMIT 1`).Scan(&first); err != nil {
		return err
	}
	return recordAwards(ctx, tx, []earnedAward{{first, AwardQuickPlayFirst}})
}

// QuickPlayStatus reads the latest draft or receipt without starting a draft.
func (s *Store) QuickPlayStatus(ctx context.Context, player string) (QuickPlayView, error) {
	var raw []byte
	err := s.db.QueryRowContext(ctx, `SELECT state FROM quickplay_drafts WHERE player_id=$1`, player).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return QuickPlayView{}, nil
	}
	if err != nil {
		return QuickPlayView{}, err
	}
	var state quickPlayState
	if err := json.Unmarshal(raw, &state); err != nil {
		return QuickPlayView{}, err
	}
	return state.view(), nil
}

func (s quickPlayState) view() QuickPlayView {
	m := match{id: s.ID, mode: Standard, matchState: s.Game, members: [2]member{{handle: "You"}, {handle: s.Opponent}}}
	return QuickPlayView{View: m.view(0), Token: s.Token}
}

func (s *Store) startQuickPlay(ctx context.Context, tx *sql.Tx, player string) (quickPlayState, error) {
	state := quickPlayState{ID: newQuickPlayToken(), Token: newQuickPlayToken(), Game: matchState{Version: 1}}
	rand.Read(state.Game.Seed[:])
	engine, err := s.engine(state.Game.Seed, 0, 0)
	if err != nil {
		return state, err
	}
	state.Game.Drafts[0], err = engine.Start()
	if err != nil {
		return state, err
	}

	// The pool is capped, so this produces a bounded random ordering with every
	// compatible roster equally likely to be first. Skip snapshots referring to
	// removed catalog data rather than creating an opponent we cannot settle.
	rows, err := tx.QueryContext(ctx, `SELECT roster FROM recent_rosters WHERE player_id<>$1 ORDER BY random()`, player)
	if err != nil {
		return state, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return state, err
		}
		var saved rosterSnapshot
		if err := json.Unmarshal(raw, &saved); err != nil {
			return state, err
		}
		opponent := draft.State{Franchise: saved.Franchise, Roster: saved.Roster}
		if !opponent.Complete() {
			continue
		}
		if odds, err := s.neutralLogOdds(opponent); err == nil {
			state.Game.Drafts[1], state.Opponent, state.OpponentOdds = opponent, "Saved roster", odds
			return state, rows.Close()
		}
	}
	if err := rows.Err(); err != nil {
		return state, err
	}
	engine, err = s.engine(state.Game.Seed, 1, 0)
	if err != nil {
		return state, err
	}
	m := match{mode: Standard, matchState: state.Game}
	m.Drafts[1], err = engine.Start()
	if err != nil {
		return state, err
	}
	if err = s.autoComplete(&m, 1); err != nil {
		return state, err
	}
	state.Game.Drafts[1], state.Opponent = m.Drafts[1], "House roster"
	state.OpponentOdds, err = s.neutralLogOdds(m.Drafts[1])
	return state, err
}

func saveRecentRoster(ctx context.Context, tx *sql.Tx, player string, d draft.State) error {
	if !d.Complete() {
		return errors.New("incomplete Quick Play roster")
	}
	raw, err := json.Marshal(rosterSnapshot{Franchise: d.Franchise, Roster: d.Roster})
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(170,21004)`); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO recent_rosters(player_id,roster) VALUES($1,$2)`, player, raw); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM recent_rosters WHERE id IN (SELECT id FROM recent_rosters ORDER BY id DESC OFFSET $1)`, recentRosterLimit)
	return err
}
