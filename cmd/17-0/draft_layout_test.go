package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSoloDrawSharesWorkspaceWithRoster(t *testing.T) {
	mux := http.NewServeMux()
	registerUI(mux, "https://example.test", false)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	markup := w.Body.String()
	tags := []string{`class="box draw-panel draft-franchise-card"`, `id="franchise-pair"`, `id="franchise-leadership"`, `class="draft-pick-workspace"`, `id="draw-title"`, `id="roster"`}
	for _, tag := range tags {
		at := strings.Index(markup, tag)
		if at < 0 {
			t.Fatalf("missing or misordered draft region: %s", tag)
		}
		markup = markup[at+len(tag):]
	}
}
