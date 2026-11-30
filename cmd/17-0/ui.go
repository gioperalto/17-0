package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"time"
)

//go:embed web/index.html web/home-online.html web/head-to-head.html web/trophy-room.html web/draft.css web/draft.js web/h5-ads.js web/trophies.css web/trophies.js web/bulma.min.css web/field.svg web/home-playboard.png web/h2h-*.js web/h2h-*.css
var draftUI embed.FS

//go:embed web/ads.txt
var adsTxt string

const searchSiteOrigin = "https://17-0.top"

var publicProfileHandle = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

func uiAssetURL(path string, body []byte) string {
	sum := sha256.Sum256(body)
	return fmt.Sprintf("%s?v=%x", path, sum[:8])
}

func versionedUIAsset(name string) string {
	body, err := draftUI.ReadFile("web/" + name)
	if err != nil {
		panic(err)
	}
	return uiAssetURL("/assets/"+name, body)
}

func registerSearchDiscovery(mux *http.ServeMux, online bool) {
	const sitemapPath = "/sitemap.xml"
	robots := "User-agent: *\nDisallow:\n\nSitemap: " + searchSiteOrigin + sitemapPath + "\n"
	sitemap := `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n" +
		"  <url><loc>" + searchSiteOrigin + "/</loc></url>\n"
	if online {
		sitemap += "  <url><loc>" + searchSiteOrigin + "/head-to-head</loc></url>\n"
	}
	sitemap += "</urlset>\n"
	serve := func(path, contentType, body string) {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", contentType)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "public, max-age=300")
			http.ServeContent(w, r, path, time.Time{}, bytes.NewReader([]byte(body)))
		})
	}
	serve("/robots.txt", "text/plain; charset=utf-8", robots)
	serve(sitemapPath, "application/xml; charset=utf-8", sitemap)
	serve("/ads.txt", "text/plain; charset=utf-8", adsTxt)
}

func registerUI(mux *http.ServeMux, origin string, online bool) {
	registerSearchDiscovery(mux, online)
	ads := configuredH5Ads()
	ads.register(mux)
	type uiAsset struct {
		path, name, mime string
		body             []byte
	}
	assets := []uiAsset{
		{path: "/assets/draft.css", name: "draft.css", mime: "text/css; charset=utf-8"},
		{path: "/assets/draft.js", name: "draft.js", mime: "text/javascript; charset=utf-8"},
		{path: "/assets/h5-ads.js", name: "h5-ads.js", mime: "text/javascript; charset=utf-8"},
		{path: "/assets/trophies.css", name: "trophies.css", mime: "text/css; charset=utf-8"},
		{path: "/assets/trophies.js", name: "trophies.js", mime: "text/javascript; charset=utf-8"},
		{path: "/assets/h2h-lobby.css", name: "h2h-lobby.css", mime: "text/css; charset=utf-8"},
		{path: "/assets/h2h-match.css", name: "h2h-match.css", mime: "text/css; charset=utf-8"},
		{path: "/assets/h2h-home.js", name: "h2h-home.js", mime: "text/javascript; charset=utf-8"},
		{path: "/assets/h2h-client.js", name: "h2h-client.js", mime: "text/javascript; charset=utf-8"},
		{path: "/assets/h2h-match.js", name: "h2h-match.js", mime: "text/javascript; charset=utf-8"},
		{path: "/assets/h2h-identity.js", name: "h2h-identity.js", mime: "text/javascript; charset=utf-8"},
		{path: "/assets/h2h-lobby.js", name: "h2h-lobby.js", mime: "text/javascript; charset=utf-8"},
		{path: "/assets/bulma.min.css", name: "bulma.min.css", mime: "text/css; charset=utf-8"},
		{path: "/assets/field.svg", name: "field.svg", mime: "image/svg+xml"},
		{path: "/assets/home-playboard.png", name: "home-playboard.png", mime: "image/png"},
		{path: "/assets/home-preview.png", name: "home-playboard.png", mime: "image/png"}, // Older cached previews.
	}
	for i := range assets {
		asset := &assets[i]
		body, err := draftUI.ReadFile("web/" + asset.name)
		if err != nil {
			panic(err) // Every registered file must be embedded at build time.
		}
		asset.body = body
	}
	read := func(name string) []byte {
		body, err := draftUI.ReadFile("web/" + name)
		if err != nil {
			panic(err)
		}
		return body
	}
	trophyRoom := read("trophy-room.html")
	registerPage := func(path, name string, body []byte) {
		body = bytes.Replace(body, []byte("<!-- trophy-room -->"), trophyRoom, 1)
		body = bytes.Replace(body, []byte("<!-- achievement-share-origin -->"),
			[]byte(`<meta name="achievement-share-origin" content="`+html.EscapeString(origin)+`">`), 1)
		// Version every asset in the document, including optional ones.
		for _, asset := range assets {
			body = bytes.ReplaceAll(body, []byte(`"`+asset.path+`"`), []byte(`"`+uiAssetURL(asset.path, asset.body)+`"`))
		}
		pageBody := body
		if path == "/head-to-head" {
			pageBody = bytes.Replace(body, []byte("<!-- lobby-canonical -->"), []byte(`<link rel="canonical" href="`+searchSiteOrigin+path+`">`), 1)
		}
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			response := pageBody
			if path == "/head-to-head" && publicProfileHandle.MatchString(r.URL.Query().Get("player")) {
				// Profiles are link-shareable client views, not independent search landing pages.
				w.Header().Set("X-Robots-Tag", "noindex")
				response = body
			}
			if online && path == "/{$}" {
				if player := r.URL.Query().Get("player"); publicProfileHandle.MatchString(player) {
					w.Header().Set("Cache-Control", "no-cache")
					http.Redirect(w, r, "/head-to-head?player="+player, http.StatusFound)
					return
				}
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
			if path == "/{$}" && ads.forRequest(r).Enabled {
				var random [18]byte
				_, _ = rand.Read(random[:])
				nonce := base64.StdEncoding.EncodeToString(random[:])
				// Only our embedded markup and static fragments reach this response.
				response = bytes.ReplaceAll(response, []byte("<script "), []byte(`<script nonce="`+nonce+`" `))
				w.Header().Set("Content-Security-Policy", h5AdsPagePolicy(nonce))
				w.Header().Set("Cache-Control", "no-store")
			}
			http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(response))
		})
	}
	home := bytes.Replace(read("index.html"), []byte("<!-- tip-jar -->"), tipJarMarkup(), 1)
	if online {
		home = bytes.Replace(home, []byte("<!-- online-group -->"), read("home-online.html"), 1)
		home = bytes.Replace(home, []byte("<!-- online-assets -->"), []byte(`<script src="/assets/h2h-client.js" defer></script>
  <script src="/assets/h2h-home.js" defer></script>`), 1)
		registerPage("/head-to-head", "head-to-head.html", read("head-to-head.html"))
	}
	registerPage("/{$}", "index.html", home)
	for _, asset := range assets {
		mux.HandleFunc("GET "+asset.path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", asset.mime)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			http.ServeContent(w, r, asset.name, time.Time{}, bytes.NewReader(asset.body))
		})
	}
}
