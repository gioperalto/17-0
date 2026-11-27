package main

import (
	"bytes"
	"embed"
	"net/http"
	"time"
)

//go:embed web/index.html web/draft.css web/draft.js web/bulma.min.css web/field.svg
var draftUI embed.FS

func registerUI(mux *http.ServeMux) {
	for _, asset := range []struct{ path, name, mime string }{
		{"/{$}", "index.html", "text/html; charset=utf-8"},
		{"/assets/draft.css", "draft.css", "text/css; charset=utf-8"},
		{"/assets/draft.js", "draft.js", "text/javascript; charset=utf-8"},
		{"/assets/bulma.min.css", "bulma.min.css", "text/css; charset=utf-8"},
		{"/assets/field.svg", "field.svg", "image/svg+xml"},
	} {
		body, err := draftUI.ReadFile("web/" + asset.name)
		if err != nil {
			panic(err) // Every registered file must be embedded at build time.
		}
		mux.HandleFunc("GET "+asset.path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", asset.mime)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			if asset.name == "index.html" {
				w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
			}
			http.ServeContent(w, r, asset.name, time.Time{}, bytes.NewReader(body))
		})
	}
}
