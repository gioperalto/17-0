package main

import (
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHeadToHeadBetaNotice(t *testing.T) {
	mux := http.NewServeMux()
	registerUI(mux, "https://example.test", true)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	home := w.Body.String()
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/head-to-head", nil))
	for _, want := range []string{
		`href="/head-to-head?mode=quickplay" aria-describedby="quickplay-description">Quick Play</a>`,
		`href="/head-to-head?mode=pro" aria-describedby="pro-arena-description">Pro Arena</a>`,
		`<span id="h2h-beta-chip" class="h2h-beta-chip">Beta</span>`,
	} {
		if !strings.Contains(home, want) {
			t.Errorf("missing homepage beta markup: %s", want)
		}
	}
	for _, want := range []string{
		`<title>Head to Head | Online Football Draft | 17–0</title>`,
		`id="h2h-title" class="title is-4">Head to Head</h1>`,
		`<span class="h2h-beta-chip">Beta</span>`,
		`aria-describedby="h2h-beta-notice"`,
		`id="h2h-beta-notice">Accounts, ranked records, and trophies saved to your account may be reset during the beta.`,
	} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("missing beta notice markup: %s", want)
		}
	}
}

func TestHomepageSharePreview(t *testing.T) {
	mux := http.NewServeMux()
	registerUI(mux, "https://example.test", false)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "https://example.test/", nil))
	for _, tag := range []string{
		`<title>17–0 | NFL History Draft Game</title>`,
		`<link rel="canonical" href="https://17-0.top/">`,
		`property="og:url" content="https://17-0.top/"`,
		`property="og:title" content="Think you know ball? Prove it."`,
		`property="og:description" content="Draft seven players from across NFL history. Can your roster go 17–0?"`,
		`property="og:image" content="https://17-0.top/assets/home-playboard.png"`,
		`name="twitter:card" content="summary_large_image"`,
		`name="twitter:image" content="https://17-0.top/assets/home-playboard.png"`,
	} {
		if !strings.Contains(w.Body.String(), tag) {
			t.Errorf("missing %s", tag)
		}
	}
	img := httptest.NewRecorder()
	mux.ServeHTTP(img, httptest.NewRequest("GET", "/assets/home-playboard.png", nil))
	if img.Code != 200 || img.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("image response: %d %s", img.Code, img.Header().Get("Content-Type"))
	}
	cfg, err := png.DecodeConfig(img.Body)
	if err != nil || cfg.Width != 1200 || cfg.Height != 630 {
		t.Fatalf("image dimensions: %+v, %v", cfg, err)
	}
}
