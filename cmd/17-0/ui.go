package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"fmt"
	"html"
	"net/http"
	"time"
)

//go:embed web/index.html web/draft.css web/draft.js web/trophies.css web/trophies.js web/bulma.min.css web/field.svg web/home-playboard.png web/h2h-*.js web/h2h-lobby.css
var draftUI embed.FS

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

func registerUI(mux *http.ServeMux, origin string, online bool) {
	type uiAsset struct {
		path, name, mime string
		body             []byte
	}
	assets := []uiAsset{
		{path: "/{$}", name: "index.html", mime: "text/html; charset=utf-8"},
		{path: "/assets/draft.css", name: "draft.css", mime: "text/css; charset=utf-8"},
		{path: "/assets/draft.js", name: "draft.js", mime: "text/javascript; charset=utf-8"},
		{path: "/assets/trophies.css", name: "trophies.css", mime: "text/css; charset=utf-8"},
		{path: "/assets/trophies.js", name: "trophies.js", mime: "text/javascript; charset=utf-8"},
		{path: "/assets/h2h-lobby.css", name: "h2h-lobby.css", mime: "text/css; charset=utf-8"},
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
	assets[0].body = bytes.Replace(assets[0].body, []byte("<!-- tip-jar -->"), tipJarMarkup(), 1)
	if online {
		assets[0].body = bytes.Replace(assets[0].body, []byte("<!-- online-assets -->"), []byte(`
  <link rel="stylesheet" href="/assets/h2h-lobby.css">
  <script src="/assets/h2h-client.js" defer></script>
  <script src="/assets/h2h-match.js" defer></script>
  <script src="/assets/h2h-identity.js" defer></script>
  <script src="/assets/h2h-lobby.js" defer></script>`), 1)
	}
	assets[0].body = bytes.Replace(assets[0].body, []byte("<!-- achievement-share-origin -->"),
		[]byte(`<meta name="achievement-share-origin" content="`+html.EscapeString(origin)+`">`), 1)
	// A browser may reuse a prior release's assets even after fetching new HTML.
	for _, asset := range assets[1:] {
		path := `"` + uiAssetURL(asset.path, asset.body) + `"`
		assets[0].body = bytes.ReplaceAll(assets[0].body, []byte(`"`+asset.path+`"`), []byte(path))
	}
	for _, asset := range assets {
		mux.HandleFunc("GET "+asset.path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", asset.mime)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			if asset.name == "index.html" {
				w.Header().Set("Cache-Control", "no-cache")
				w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
			}
			http.ServeContent(w, r, asset.name, time.Time{}, bytes.NewReader(asset.body))
		})
	}
}
