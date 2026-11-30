package headtohead

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"time"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/simulation"
)

var Slots = [...]string{"QB", "RB", "WR1", "WR2", "TE", "D/ST", "K"}

func Role(slot int) string {
	if slot == int(draft.WR1) || slot == int(draft.WR2) {
		return "WR"
	}
	return Slots[slot]
}

type Pick struct {
	Revision int    `json:"revision"`
	Slot     string `json:"slot"`
	PlayerID string `json:"player_id,omitempty"`
}

type Reroll struct {
	Revision int
	Control  draft.RerollControl
}

var ErrDraftComplete = errors.New("H2H draft complete")

type matchState struct {
	Version int
	Seed    [32]byte
	Drafts  [2]draft.State
	Picks   [2][]Pick
	Rerolls [2][]Reroll // additive to v1; absent in matches created before rerolls
	Outcome *outcome
}

func (m *matchState) revision(side int) int {
	return len(m.Picks[side]) + len(m.Rerolls[side])
}

type outcome struct {
	Winner int
	Chance float64 // seat 0 wins with this probability
	After  [2]int
}

type member struct {
	id, handle string
	score      int
}

type match struct {
	id       string
	ranked   bool
	mode     Mode
	deadline time.Time
	members  [2]member
	matchState
}

// View contains only data the requesting participant may see.
type View struct {
	ID            string
	Ranked        bool
	Mode          Mode
	Deadline      time.Time
	Opponent      string
	OpponentReady bool
	Draft         draft.State
	Revision      int
	Result        *Result
}

type Result struct {
	Winner                  string
	WinProbability          float64
	OpponentDraft           draft.State
	ScoreBefore, ScoreAfter *int
}

func (m match) view(side int) View {
	other := 1 - side
	v := View{ID: m.id, Ranked: m.ranked, Mode: m.mode, Deadline: m.deadline.UTC(), Opponent: m.members[other].handle,
		OpponentReady: m.Drafts[other].Complete(), Draft: m.Drafts[side], Revision: m.revision(side)}
	if m.Outcome != nil {
		chance := m.Outcome.Chance
		if side == 1 {
			chance = 1 - chance
		}
		v.Result = &Result{Winner: m.members[m.Outcome.Winner].handle, WinProbability: chance, OpponentDraft: m.Drafts[other]}
		if m.ranked {
			v.Result.ScoreBefore = &m.members[side].score
			v.Result.ScoreAfter = &m.Outcome.After[side]
		}
	}
	return v
}

func derive(seed [32]byte, domain, step byte) [32]byte {
	var in [34]byte
	copy(in[:], seed[:])
	in[32], in[33] = domain, step
	return sha256.Sum256(in[:])
}

func (s *Store) engine(seed [32]byte, domain, step int) (*draft.Engine, error) {
	r := rand.New(rand.NewChaCha8(derive(seed, byte(domain), byte(step))))
	return draft.New(s.source, r.IntN)
}

func (s *Store) Match(ctx context.Context, id, player string, pick *Pick) (View, error) {
	if pick == nil {
		return s.updateMatch(ctx, id, player, nil)
	}
	return s.updateMatch(ctx, id, player, func(m *match, side int) (bool, error) {
		return s.applyPick(m, side, *pick)
	})
}

func (s *Store) Reroll(ctx context.Context, id, player string, command Reroll) (View, error) {
	return s.updateMatch(ctx, id, player, func(m *match, side int) (bool, error) {
		return s.applyReroll(m, side, command)
	})
}

func (s *Store) updateMatch(ctx context.Context, id, player string, apply func(*match, int) (bool, error)) (out View, err error) {
	if player == "" {
		return out, ErrMissing
	}
	err = transact(ctx, s.db, func(tx *sql.Tx) error {
		m, err := loadMatch(ctx, tx, id, player)
		if err != nil {
			return err
		}
		side := 0
		if m.members[1].id == player {
			side = 1
		}
		if m.Outcome == nil {
			var now time.Time
			// Sample the DB clock after obtaining the row lock, never from the
			// client or from a transaction timestamp captured before lock waits.
			if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
				return err
			}
			switch {
			case !now.Before(m.deadline):
				if err := s.settle(ctx, tx, &m); err != nil {
					return err
				}
			case apply != nil:
				changed, err := apply(&m, side)
				if err != nil {
					return err
				}
				if changed {
					if m.Drafts[0].Complete() && m.Drafts[1].Complete() {
						if err := s.settle(ctx, tx, &m); err != nil {
							return err
						}
					} else if err := saveMatch(ctx, tx, m); err != nil {
						return err
					}
				}
			}
		}
		out = m.view(side)
		return nil
	})
	return out, err
}

func loadMatch(ctx context.Context, tx *sql.Tx, id, player string) (match, error) {
	m := match{id: id}
	var raw []byte
	err := tx.QueryRowContext(ctx, `
 SELECT ranked,mode,deadline,state FROM h2h_matches g WHERE g.id=$1
 AND ($2='' OR EXISTS(SELECT 1 FROM h2h_members WHERE match_id=g.id AND player_id=$2))
 FOR UPDATE`, id, player).Scan(&m.ranked, &m.mode, &m.deadline, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrMissing
	}
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(raw, &m.matchState); err != nil {
		return m, err
	}
	if m.Version != 1 {
		return m, fmt.Errorf("unsupported H2H match version %d", m.Version)
	}
	rows, err := tx.QueryContext(ctx, `SELECT m.seat,m.player_id,p.handle,m.score_before FROM h2h_members m JOIN players p ON p.id=m.player_id WHERE m.match_id=$1`, id)
	if err != nil {
		return m, err
	}
	defer rows.Close()
	for rows.Next() {
		var seat int
		var p member
		if err := rows.Scan(&seat, &p.id, &p.handle, &p.score); err != nil {
			return m, err
		}
		m.members[seat] = p
	}
	if err := rows.Err(); err != nil {
		return m, err
	}
	if m.members[0].id == "" || m.members[1].id == "" {
		return m, errors.New("incomplete H2H membership")
	}
	return m, nil
}

func (s *Store) applyPick(m *match, side int, p Pick) (bool, error) {
	if m.mode == Pro && p.PlayerID != "" {
		return false, ErrPick
	}
	history := m.Picks[side]
	if p.Revision != m.revision(side) {
		for _, prior := range history {
			if prior == p {
				return false, nil
			}
		}
		return false, ErrConflict
	}
	for slot, name := range Slots {
		if p.Slot != name {
			continue
		}
		engine, err := s.engine(m.Seed, side, 1+len(history))
		if err != nil {
			return false, err
		}
		var next draft.State
		if p.PlayerID == "" {
			next, err = engine.Pick(m.Drafts[side], draft.Slot(slot))
		} else {
			next, err = engine.PickPlayer(m.Drafts[side], draft.Slot(slot), p.PlayerID)
		}
		if err != nil {
			return false, ErrPick
		}
		m.Drafts[side] = next
		m.Picks[side] = append(history, p)
		return true, nil
	}
	return false, ErrPick
}

func (s *Store) applyReroll(m *match, side int, command Reroll) (bool, error) {
	history := m.Rerolls[side]
	if command.Revision != m.revision(side) {
		for _, prior := range history {
			if prior == command {
				return false, nil
			}
		}
		return false, ErrConflict
	}
	if m.Drafts[side].Complete() {
		return false, ErrDraftComplete
	}
	// Domains 0 and 1 are the pick streams, and 2 is settlement.
	engine, err := s.engine(m.Seed, 3+side, command.Revision)
	if err != nil {
		return false, err
	}
	next, err := engine.Reroll(m.Drafts[side], command.Control)
	if err != nil {
		return false, err
	}
	m.Drafts[side] = next
	m.Rerolls[side] = append(history, command)
	return true, nil
}

func (s *Store) autoComplete(m *match, side int) error {
	for i := len(m.Picks[side]); !m.Drafts[side].Complete(); i++ {
		picked := false
		for slot, selection := range m.Drafts[side].Roster {
			if selection.ID != "" {
				continue
			}
			engine, err := s.engine(m.Seed, side, i+1)
			if err != nil {
				return err
			}
			next, err := engine.Pick(m.Drafts[side], draft.Slot(slot))
			if err == nil {
				m.Drafts[side] = next
				picked = true
				break
			}
		}
		if !picked {
			return errors.New("no legal H2H auto-pick")
		}
	}
	return nil
}

func saveMatch(ctx context.Context, tx *sql.Tx, m match) error {
	raw, err := json.Marshal(m.matchState)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE h2h_matches SET state=$2::jsonb, settled_at=CASE WHEN $3 THEN clock_timestamp() ELSE NULL END WHERE id=$1`, m.id, string(raw), m.Outcome != nil)
	return err
}

func (s *Store) settle(ctx context.Context, tx *sql.Tx, m *match) error {
	var logOdds [2]float64
	for side := range m.Drafts {
		if err := s.autoComplete(m, side); err != nil {
			return err
		}
		odds, err := s.neutralLogOdds(m.Drafts[side])
		if err != nil {
			return err
		}
		logOdds[side] = odds
	}
	chance := 1 / (1 + math.Exp(logOdds[1]-logOdds[0]))
	winner := 0
	if rand.New(rand.NewChaCha8(derive(m.Seed, 2, 0))).Float64() >= chance {
		winner = 1
	}
	scores := [2]int{m.members[0].score, m.members[1].score}
	if m.ranked {
		// Serialize ranked standings writes and their placement snapshot across
		// disjoint matches, including matches settled by the deadline worker.
		if _, err := tx.ExecContext(ctx, rankedSettlementLock); err != nil {
			return err
		}
		scores[winner], scores[1-winner] = Settle(scores[winner], scores[1-winner])
		update := `UPDATE players SET score=$2,wins=wins+CASE WHEN $3 THEN 1 ELSE 0 END,losses=losses+CASE WHEN $3 THEN 0 ELSE 1 END WHERE id=$1 AND score=$4`
		if m.mode == Pro {
			update = `UPDATE players SET pro_score=$2,pro_wins=pro_wins+CASE WHEN $3 THEN 1 ELSE 0 END,pro_losses=pro_losses+CASE WHEN $3 THEN 0 ELSE 1 END WHERE id=$1 AND pro_score=$4`
		}
		for side, p := range m.members {
			won := side == winner
			if _, err := tx.ExecContext(ctx, `INSERT INTO h2h_rating_events(match_id,player_id,score_before,score_after,won) VALUES($1,$2,$3,$4,$5)`, m.id, p.id, p.score, scores[side], won); err != nil {
				return err
			}
			res, err := tx.ExecContext(ctx, update, p.id, scores[side], won, p.score)
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil || n != 1 {
				return errors.Join(errors.New("H2H rating changed during match"), err)
			}
		}
	}
	m.Outcome = &outcome{Winner: winner, Chance: chance, After: scores}
	if err := saveMatch(ctx, tx, *m); err != nil {
		return err
	}
	if m.ranked && m.mode == Pro {
		if err := settlementAwards(ctx, tx, m); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `UPDATE h2h_members SET active=false WHERE match_id=$1`, m.id)
	return err
}

func (s *Store) neutralLogOdds(d draft.State) (float64, error) {
	roster := make([]simulation.RatedPlayer, 0, len(d.Roster))
	for slot, p := range d.Roster {
		role := Role(slot)
		c, ok := Candidate(s.source, p.Draw, role, p.ID)
		if !ok {
			return 0, fmt.Errorf("drafted %s unavailable in H2H catalog", role)
		}
		rating := 50.0 // Missing historical ratings are neutral; never expose a fabricated rating.
		if c.Rating != nil {
			rating = *c.Rating
		}
		roster = append(roster, simulation.RatedPlayer{ID: p.ID, Role: role, Rating: rating})
	}
	model, err := simulation.NewWinModel(roster, 50, 50, [simulation.Games]simulation.Matchup{})
	if err != nil {
		return 0, err
	}
	p := model(1, nil)
	return math.Log(p / (1 - p)), nil
}

func Candidate(source draft.Source, draw catalog.TeamKey, role, id string) (catalog.Candidate, bool) {
	for _, c := range source.Candidates(draw, role) {
		if c.ID == id {
			return c, true
		}
	}
	return catalog.Candidate{}, false
}

// AdvanceExpired completes due games even when both clients disconnect. Each
// transaction owns one row; concurrent workers skip rows already being settled.
func (s *Store) AdvanceExpired(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM h2h_matches WHERE settled_at IS NULL AND deadline<=CURRENT_TIMESTAMP ORDER BY deadline,id`)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var failures error
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := transact(ctx, s.db, func(tx *sql.Tx) error {
			var claimed string
			err := tx.QueryRowContext(ctx, `SELECT id FROM h2h_matches WHERE id=$1 AND settled_at IS NULL AND deadline<=clock_timestamp() FOR UPDATE SKIP LOCKED`, id).Scan(&claimed)
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			m, err := loadMatch(ctx, tx, claimed, "")
			if err != nil {
				return err
			}
			return s.settle(ctx, tx, &m)
		})
		if err != nil {
			failures = errors.Join(failures, fmt.Errorf("settle %s: %w", id, err))
		}
	}
	return failures
}
