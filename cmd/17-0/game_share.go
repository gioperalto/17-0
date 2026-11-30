package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gioperalto/17-0/internal/simulation"
)

const railwayShareOrigin = "https://17-0-production-3fa30efe.up.railway.app"

var railwayDomain = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.up\.railway\.app$`)

// Accept a bare HTTPS DNS origin, not an arbitrary URL or request hostname.
var publicGameOrigin = regexp.MustCompile(`^https://(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

// Only server configuration contributes to share URLs, never request headers.
func shareOrigin() string {
	if origin := strings.TrimSuffix(os.Getenv("PUBLIC_GAME_URL"), "/"); len(origin) <= len("https://")+253 && publicGameOrigin.MatchString(origin) {
		return origin
	}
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
	// The browser's URL.origin serialization omits the default HTTP port.
	if port == ":80" {
		port = ""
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

const shareKeyFile = ".17-0-share-signing-v1"

type shareKey [32]byte

func loadShareKey(mount string, railway bool) (shareKey, error) {
	if mount != "" || railway {
		return loadVolumeSigningKey(mount, shareKeyFile)
	}
	var key shareKey
	rand.Read(key[:])
	return key, nil
}

func (key shareKey) signature(path string) string {
	mac := hmac.New(sha256.New, key[:])
	mac.Write([]byte("17-0:result-card:v1\x00" + path))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// The timestamp is a canonical Unix second, covered by the same signature
// as the record and mode. The legacy signed message ended at the win count.
func (key shareKey) verifyCard(base, proof string) (time.Time, bool) {
	stamp, sig, timestamped := strings.Cut(proof, ".")
	if !timestamped {
		return time.Time{}, hmac.Equal([]byte(proof), []byte(key.signature(base)))
	}
	second, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil || second <= 0 || second > 253402300799 || strconv.FormatInt(second, 10) != stamp ||
		!hmac.Equal([]byte(sig), []byte(key.signature(base+"/"+stamp))) {
		return time.Time{}, false
	}
	return time.Unix(second, 0).UTC(), true
}

func makeResultShare(key shareKey, origin, mode string, wins int, generated time.Time) *resultShare {
	if key == (shareKey{}) || origin == "" || !validGameMode(mode) || wins < 0 || wins > simulation.Games || generated.Unix() <= 0 || generated.Year() > 9999 {
		return nil
	}
	path := sharePath(mode, wins)
	stamp := strconv.FormatInt(generated.Unix(), 10)
	link := origin + path + "/" + stamp + "." + key.signature(path+"/"+stamp)
	grade, _ := resultGrade(wins)
	q := url.Values{"url": {link}, "text": {fmt.Sprintf("My 17–0 draft: %d–%d, grade %s (%s).", wins, simulation.Games-wins, grade, modeLabel(mode))}}
	return &resultShare{URL: link, Intent: "https://x.com/intent/tweet?" + q.Encode()}
}

var sharePage = template.Must(template.New("share").Parse(`<!doctype html>
<html lang="en" data-theme="light"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title><meta name="description" content="{{.Description}}"><meta name="robots" content="noindex">
<link rel="canonical" href="{{.URL}}">
<meta property="og:type" content="website"><meta property="og:title" content="{{.Title}}">
<meta property="og:description" content="{{.Description}}"><meta property="og:url" content="{{.URL}}">
<meta property="og:image" content="{{.Image}}"><meta property="og:image:type" content="image/png">
<meta property="og:image:width" content="1200"><meta property="og:image:height" content="630">
<meta property="og:image:alt" content="{{.Title}}">
<meta name="twitter:card" content="summary_large_image"><meta name="twitter:title" content="{{.Title}}">
<meta name="twitter:description" content="{{.Description}}"><meta name="twitter:image" content="{{.Image}}">
<meta name="twitter:image:alt" content="{{.Title}}">
<link rel="stylesheet" href="{{.BulmaCSS}}"><link rel="stylesheet" href="{{.DraftCSS}}"></head>
<body class="share-page"><header class="masthead"><div class="shell masthead-inner"><span class="wordmark">17–0</span><span class="eyebrow">Historical football draft</span></div></header>
<main class="shell"><section class="box share-panel"><span class="share-verified">Verified result</span><h1>{{.Title}}</h1>
{{if .GeneratedISO}}<p>Result generated: <time datetime="{{.GeneratedISO}}">{{.GeneratedLabel}}</time></p>{{else}}<p>Generation time wasn’t recorded for this scorecard.</p>{{end}}
<img src="{{.Path}}/card.png" width="1200" height="630" alt="{{.Title}}">
<p>17–0 verified this record and difficulty, not who played it.</p>
<a class="button primary" href="/">Draft your roster</a></section></main></body></html>`))

func registerShare(mux *http.ServeMux, origin string, key shareKey) {
	bulmaCSS, draftCSS := versionedUIAsset("bulma.min.css"), versionedUIAsset("draft.css")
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
			base := sharePath(mode, wins)
			sig := r.PathValue("sig")
			path := base + "/" + sig
			expected := path
			if image {
				expected += "/card.png"
			}
			if err != nil || wins < 0 || wins > simulation.Games || !validGameMode(mode) || r.URL.EscapedPath() != expected || r.URL.RawQuery != "" || r.URL.ForceQuery || key == (shareKey{}) {
				w.Header().Set("Cache-Control", "no-store")
				http.NotFound(w, r)
				return
			}
			generated, verified := key.verifyCard(base, sig)
			if !verified {
				w.Header().Set("Cache-Control", "no-store")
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
			data := struct{ Title, Description, URL, Image, Path, BulmaCSS, DraftCSS, GeneratedISO, GeneratedLabel string }{
				fmt.Sprintf("%d–%d · Grade %s · %s", wins, simulation.Games-wins, grade, modeLabel(mode)),
				"A verified result from the 17–0 historical football draft.", origin + path, origin + path + "/card.png", path, bulmaCSS, draftCSS, "", "",
			}
			if !generated.IsZero() {
				data.GeneratedISO = generated.Format(time.RFC3339)
				data.GeneratedLabel = generated.Format("Monday, January 2, 2006 at 15:04:05 MST")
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
	mux.HandleFunc("GET /share/{mode}/{wins}", func(w http.ResponseWriter, r *http.Request) {
		mode, raw := r.PathValue("mode"), r.PathValue("wins")
		wins, err := strconv.Atoi(raw)
		w.Header().Set("Cache-Control", "no-store")
		if err != nil || wins < 0 || wins > simulation.Games || !validGameMode(mode) || r.URL.EscapedPath() != sharePath(mode, wins) || r.URL.RawQuery != "" || r.URL.ForceQuery {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/", http.StatusFound)
	})
	mux.HandleFunc("GET /share/{mode}/{wins}/{sig}", handler(false))
	mux.HandleFunc("GET /share/{mode}/{wins}/{sig}/card.png", handler(true))
}
