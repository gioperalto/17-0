package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestHeadToHeadPage(t *testing.T) {
	mux := http.NewServeMux()
	registerUI(mux, "https://example.test", true)
	get := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		return w
	}
	page := get("GET", "/head-to-head?player=velvet-blitz")
	if page.Code != http.StatusOK || page.Header().Get("Cache-Control") != "no-cache" || !strings.Contains(page.Header().Get("Content-Security-Policy"), "connect-src 'self'") {
		t.Fatalf("unexpected H2H page response: %d %v", page.Code, page.Header())
	}
	const logo = `<a class="wordmark" id="game-wordmark" href="/" aria-label="17–0 home">17–0</a>`
	if !strings.Contains(get("GET", "/").Body.String(), logo) {
		t.Error("homepage wordmark must be a native home link")
	}
	for _, want := range []string{`<main `, `<h1 id="h2h-title"`, logo, `id="h2h-match-view"`, `id="trophy-room"`, `name="achievement-share-origin" content="https://example.test"`} {
		if !strings.Contains(page.Body.String(), want) {
			t.Errorf("H2H page is missing %s", want)
		}
	}
	for _, unwanted := range []string{`<dialog id="h2h-lobby"`, `id="setup"`, `/assets/draft.js`, `href="/">Home</a>`, `href="/">Go Home</a>`} {
		if strings.Contains(page.Body.String(), unwanted) {
			t.Errorf("H2H page contains %s", unwanted)
		}
	}
	for _, name := range []string{"h2h-lobby.css", "h2h-client.js", "h2h-match.js", "h2h-identity.js", "h2h-lobby.js", "trophies.js"} {
		path := "/assets/" + name
		asset := get("GET", path)
		sum := sha256.Sum256(asset.Body.Bytes())
		if asset.Code != http.StatusOK || !strings.Contains(page.Body.String(), fmt.Sprintf(`"%s?v=%x"`, path, sum[:8])) {
			t.Errorf("H2H page does not reference the current %s", path)
		}
	}
	matchCSS := get("GET", "/assets/h2h-match.css")
	if matchCSS.Code == http.StatusOK {
		sum := sha256.Sum256(matchCSS.Body.Bytes())
		if !strings.Contains(page.Body.String(), fmt.Sprintf(`"/assets/h2h-match.css?v=%x"`, sum[:8])) {
			t.Error("H2H page does not reference the embedded match stylesheet")
		}
	} else if strings.Contains(page.Body.String(), "/assets/h2h-match.css") {
		t.Error("H2H page links a missing match stylesheet")
	}
	if head := get("HEAD", "/head-to-head"); head.Code != http.StatusOK || head.Body.Len() != 0 {
		t.Errorf("unexpected HEAD response: %d", head.Code)
	}
	legacy := get("GET", "/?player=velvet-blitz")
	if legacy.Code != http.StatusFound || legacy.Header().Get("Location") != "/head-to-head?player=velvet-blitz" {
		t.Errorf("legacy profile link did not redirect: %d %s", legacy.Code, legacy.Header().Get("Location"))
	}
	if invalid := get("GET", "/?player=..%2Foutside"); invalid.Code != http.StatusOK {
		t.Errorf("invalid profile query should leave home intact, got %d", invalid.Code)
	}
}

func TestHomepageModeGroupsFollowOnlineAvailability(t *testing.T) {
	for _, online := range []bool{false, true} {
		mux := http.NewServeMux()
		registerUI(mux, "https://example.test", online)
		get := func(path string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			return w
		}
		home := get("/").Body.String()
		solo := regexp.MustCompile(`(?s)<section[^>]+aria-labelledby="solo-title"[^>]*>.*?</section>`).FindString(home)
		for _, want := range []string{`>Solo</h3>`, `id="start-standard"`, `id="start-pro"`} {
			if !strings.Contains(solo, want) {
				t.Errorf("Solo group is missing %s (online=%v)", want, online)
			}
		}
		group := regexp.MustCompile(`(?s)<section[^>]+aria-labelledby="online-title"[^>]*>.*?</section>`).FindString(home)
		if (group != "") != online || online && (!strings.Contains(group, `>Online</h3>`) || !strings.Contains(group, `href="/head-to-head?mode=quickplay"`) || !strings.Contains(group, `href="/head-to-head?mode=pro"`) || !strings.Contains(group, `>Beta</span>`)) {
			t.Errorf("unexpected Online group when online=%v: %q", online, group)
		}
		if strings.Contains(home, `/assets/h2h-home.js?v=`) != online {
			t.Error("homepage account bootstrapping should follow online availability")
		}
		if strings.Contains(home, `id="h2h-lobby"`) || strings.Contains(home, `h2h-lobby.js`) {
			t.Error("homepage should not mount the lobby")
		}
		if !online && (get("/head-to-head").Code != http.StatusNotFound || get("/?player=velvet-blitz").Code != http.StatusOK) {
			t.Error("offline mode should have no H2H route or legacy redirect")
		}
	}
}
