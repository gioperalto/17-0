package main

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/gioperalto/17-0/internal/simulation"
)

const railwayShareOrigin = "https://17-0-production-3fa30efe.up.railway.app"

var railwayDomain = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.up\.railway\.app$`)

// Only server configuration contributes to share URLs, never request headers.
func shareOrigin() string {
	if domain := os.Getenv("RAILWAY_PUBLIC_DOMAIN"); railwayDomain.MatchString(domain) {
		return "https://" + domain
	}
	if os.Getenv("RAILWAY_ENVIRONMENT_ID") != "" || os.Getenv("RAILWAY_PUBLIC_DOMAIN") != "" {
		return railwayShareOrigin
	}
	port, err := listenAddr(os.Getenv("PORT"))
	if err != nil {
		port = ":8080"
	}
	return "http://127.0.0.1" + port
}

func resultGrade(wins int) (grade, tone string) {
	switch {
	case wins == 17:
		return "S+", "gold"
	case wins == 16:
		return "S", "dark-green"
	case wins >= 12:
		return "A", "emerald"
	case wins >= 10:
		return "B", "light-green"
	case wins >= 7:
		return "C", "yellow"
	case wins >= 5:
		return "D", "orange"
	default:
		return "F", "red"
	}
}

type resultShare struct {
	URL    string `json:"url"`
	Intent string `json:"intent_url"`
}

func modeLabel(mode string) string {
	if mode == "pro" {
		return "Pro · Hard"
	}
	return "Standard"
}

func sharePath(mode string, wins int) string { return fmt.Sprintf("/share/%s/%d", mode, wins) }

func makeResultShare(origin, mode string, wins int) *resultShare {
	if origin == "" {
		return nil
	}
	link := origin + sharePath(mode, wins)
	grade, _ := resultGrade(wins)
	q := url.Values{"url": {link}, "text": {fmt.Sprintf("My 17–0 draft: %d–%d, grade %s (%s).", wins, simulation.Games-wins, grade, modeLabel(mode))}}
	return &resultShare{URL: link, Intent: "https://x.com/intent/tweet?" + q.Encode()}
}

var sharePage = template.Must(template.New("share").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title><meta name="description" content="{{.Description}}">
<link rel="canonical" href="{{.URL}}">
<meta property="og:type" content="website"><meta property="og:title" content="{{.Title}}">
<meta property="og:description" content="{{.Description}}"><meta property="og:url" content="{{.URL}}">
<meta property="og:image" content="{{.Image}}"><meta property="og:image:type" content="image/png">
<meta property="og:image:width" content="1200"><meta property="og:image:height" content="630">
<meta property="og:image:alt" content="{{.Title}}">
<meta name="twitter:card" content="summary_large_image"><meta name="twitter:title" content="{{.Title}}">
<meta name="twitter:description" content="{{.Description}}"><meta name="twitter:image" content="{{.Image}}">
<meta name="twitter:image:alt" content="{{.Title}}">
<link rel="stylesheet" href="/assets/draft.css"></head>
<body class="share-page"><main class="shell"><h1>{{.Title}}</h1><p>{{.Description}}</p>
<img src="{{.Path}}/card.png" width="1200" height="630" alt="{{.Title}}">
<p>This public card shows the record, grade and difficulty only. It isn't a verified leaderboard entry and doesn't include the draft or recap.</p>
<a class="button primary" href="/">Draft your roster</a></main></body></html>`))

func registerShare(mux *http.ServeMux, origin string) {
	// Only 36 possible images; render each at most once per process.
	type card struct {
		once sync.Once
		png  []byte
		err  error
	}
	var cards [2][simulation.Games + 1]card
	handler := func(image bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			mode, raw := r.PathValue("mode"), r.PathValue("wins")
			wins, err := strconv.Atoi(raw)
			path := sharePath(mode, wins)
			expected := path
			if image {
				expected += "/card.png"
			}
			if err != nil || wins < 0 || wins > simulation.Games || !validGameMode(mode) || r.URL.EscapedPath() != expected || r.URL.RawQuery != "" || r.URL.ForceQuery {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "public, max-age=3600")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			if image {
				modeIndex := 0
				if mode == "pro" {
					modeIndex = 1
				}
				c := &cards[modeIndex][wins]
				c.once.Do(func() { c.png, c.err = makeSharePNG(mode, wins) })
				if c.err != nil {
					w.Header().Set("Cache-Control", "no-store")
					http.Error(w, "Card unavailable", http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "image/png")
				http.ServeContent(w, r, "card.png", time.Time{}, bytes.NewReader(c.png))
				return
			}
			grade, _ := resultGrade(wins)
			data := struct{ Title, Description, URL, Image, Path string }{
				fmt.Sprintf("%d–%d · Grade %s · %s", wins, simulation.Games-wins, grade, modeLabel(mode)),
				"A fictional season from the 17–0 historical football draft.", origin + path, origin + path + "/card.png", path,
			}
			var buf bytes.Buffer
			if err := sharePage.Execute(&buf, data); err != nil {
				w.Header().Set("Cache-Control", "no-store")
				http.Error(w, "Card unavailable", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self'; base-uri 'none'; frame-ancestors 'none'")
			http.ServeContent(w, r, "share.html", time.Time{}, bytes.NewReader(buf.Bytes()))
		}
	}
	mux.HandleFunc("GET /share/{mode}/{wins}", handler(false))
	mux.HandleFunc("GET /share/{mode}/{wins}/card.png", handler(true))
}
