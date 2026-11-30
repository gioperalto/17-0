package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"html/template"
	"net/http"
	"time"
)

func (key shareKey) achievementSignature(id string) string {
	mac := hmac.New(sha256.New, key[:])
	mac.Write([]byte("17-0:achievement:v1\x00" + id))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func achievementPath(id string) string { return "/achievements/" + id }

func signAchievements(key shareKey, origin string, awards []achievement) []achievement {
	if key != (shareKey{}) && origin != "" {
		// These are copies returned by the evaluator, not the public catalog.
		for i, a := range awards {
			awards[i].URL = origin + achievementPath(a.ID) + "?proof=" + key.achievementSignature(a.ID)
		}
	}
	return awards
}

var achievementSharePage = template.Must(template.New("achievement").Parse(`<!doctype html>
<html lang="en" data-theme="light"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Award.Name}} · 17–0</title><meta name="description" content="{{.Award.Criteria}}"><meta name="robots" content="noindex">
<link rel="canonical" href="{{.URL}}">
<meta property="og:type" content="website"><meta property="og:title" content="{{.Award.Name}} · 17–0">
<meta property="og:description" content="{{.Award.Criteria}}"><meta property="og:url" content="{{.URL}}">
<meta property="og:image" content="{{.Image}}">
<meta name="twitter:card" content="summary_large_image"><meta name="twitter:title" content="{{.Award.Name}} · 17–0">
<meta name="twitter:description" content="{{.Award.Criteria}}"><meta name="twitter:image" content="{{.Image}}">
<link rel="stylesheet" href="{{.BulmaCSS}}"><link rel="stylesheet" href="{{.DraftCSS}}"></head>
<body class="share-page"><header class="masthead"><div class="shell masthead-inner"><span class="wordmark">17–0</span><span class="eyebrow">Historical football draft</span></div></header>
<main class="shell"><section class="box share-panel"><span class="share-verified">Verified achievement</span><h1>{{.Award.Name}}</h1>
<p>{{.Award.Mark}} · {{.Award.Criteria}}</p>
<p>17–0 verified the achievement, not the identity of the player sharing it.</p>
<a class="button primary" href="/">Draft your roster</a></section></main></body></html>`))

func registerAchievementShare(mux *http.ServeMux, origin string, key shareKey) {
	bulmaCSS, draftCSS := versionedUIAsset("bulma.min.css"), versionedUIAsset("draft.css")
	mux.HandleFunc("GET /achievements/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		id := r.PathValue("id")
		var award achievement
		for _, a := range soloAchievementCatalog {
			if a.ID == id {
				award = a
				break
			}
		}
		path := achievementPath(id)
		if key == (shareKey{}) || award.ID == "" || r.URL.EscapedPath() != path ||
			!hmac.Equal([]byte(r.URL.RawQuery), []byte("proof="+key.achievementSignature(id))) {
			http.NotFound(w, r)
			return
		}
		data := struct {
			Award                          achievement
			URL, Image, BulmaCSS, DraftCSS string
		}{award, origin + path + "?" + r.URL.RawQuery, origin + "/assets/home-playboard.png", bulmaCSS, draftCSS}
		var buf bytes.Buffer
		if err := achievementSharePage.Execute(&buf, data); err != nil {
			http.Error(w, "Achievement unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=3600")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; base-uri 'none'; frame-ancestors 'none'")
		http.ServeContent(w, r, "achievement.html", time.Time{}, bytes.NewReader(buf.Bytes()))
	})
}
