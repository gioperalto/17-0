package main

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gioperalto/17-0/internal/headtohead"
)

const (
	leaderboardPageSize  = 20
	leaderboardPageCount = 5
)

type leaderboardEntry struct {
	Rank   int    `json:"rank"`
	Handle string `json:"handle"`
	Score  *int   `json:"score,omitempty"`
	Wins   int    `json:"wins"`
	Losses int    `json:"losses"`
}

func (api *h2hAPI) leaderboard(w http.ResponseWriter, r *http.Request) {
	if api == nil {
		gameError(w, http.StatusServiceUnavailable, "h2h_unavailable")
		return
	}
	page := 1
	query, err := url.ParseQuery(r.URL.RawQuery)
	columns, from, order := `handle, pro_score, pro_wins, pro_losses`, ` FROM players`, headtohead.ProRankingOrder
	quickPlay := false
	if modes, ok := query["mode"]; ok {
		if len(modes) != 1 || (modes[0] != "quickplay" && modes[0] != "pro") {
			gameError(w, http.StatusBadRequest, "invalid_mode")
			return
		}
		if modes[0] == "quickplay" {
			quickPlay = true
			columns, from, order = `p.handle, s.wins, s.losses`, headtohead.QuickPlayRankingFrom, headtohead.QuickPlayRankingOrder
		}
	}
	if pages, ok := query["page"]; ok {
		if len(pages) != 1 || len(pages[0]) != 1 {
			gameError(w, http.StatusBadRequest, "invalid_page")
			return
		}
		page, _ = strconv.Atoi(pages[0])
	}
	if err != nil || page < 1 || page > leaderboardPageCount {
		gameError(w, http.StatusBadRequest, "invalid_page")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	offset := (page - 1) * leaderboardPageSize
	limit := leaderboardPageSize
	if page < leaderboardPageCount {
		limit++ // Look one row ahead without counting the entire player table.
	}
	rows, err := api.accounts.db.QueryContext(ctx, `SELECT `+columns+from+`
  ORDER BY `+order+` LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		writeH2HError(w, err)
		return
	}
	defer rows.Close()
	entries := make([]leaderboardEntry, 0, limit)
	for rows.Next() {
		entry := leaderboardEntry{Rank: offset + len(entries) + 1}
		dest := []any{&entry.Handle, &entry.Wins, &entry.Losses}
		if !quickPlay {
			dest = []any{&entry.Handle, &entry.Score, &entry.Wins, &entry.Losses}
		}
		if err := rows.Scan(dest...); err != nil {
			writeH2HError(w, err)
			return
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		writeH2HError(w, err)
		return
	}
	hasNext := len(entries) > leaderboardPageSize
	if hasNext {
		entries = entries[:leaderboardPageSize]
	}
	writeGameJSON(w, http.StatusOK, struct {
		Page    int                `json:"page"`
		Entries []leaderboardEntry `json:"entries"`
		HasNext bool               `json:"has_next"`
	}{Page: page, Entries: entries, HasNext: hasNext})
}
