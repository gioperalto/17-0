package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestSoloAdLayoutMarkup(t *testing.T) {
	mux := http.NewServeMux()
	registerUI(mux, "https://17-0.top", true)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	page := w.Body.String()
	slot := strings.Index(page, `<div id="ad-footer-slot" aria-hidden="true"></div>`)
	if slot < strings.LastIndex(page, `</dialog>`) || slot < 0 || strings.Count(page, `id="ad-footer-slot"`) != 1 {
		t.Fatal("expected a single empty footer slot outside all dialogs")
	}
	if !regexp.MustCompile(`<dialog id="results-dialog"[^>]*class="modal-card"`).MatchString(page) {
		t.Fatal("expected native results dialog with Bulma modal-card class")
	}
}

func TestH5AdsConfiguration(t *testing.T) {
	t.Setenv("RAILWAY_ENVIRONMENT_ID", "")
	t.Setenv("RAILWAY_PUBLIC_DOMAIN", "")
	for _, tc := range []struct {
		name, flag, client, mock, host string
		want, wantMock                 bool
	}{
		{"default", "", "", "", "17-0.top", false, false},
		{"client alone", "", "ca-pub-1234567890123456", "", "17-0.top", false, false},
		{"missing client", "true", "", "", "17-0.top", false, false},
		{"invalid client", "true", `ca-pub-"><script>`, "", "17-0.top", false, false},
		{"invalid flag", "1", "ca-pub-1234567890123456", "", "17-0.top", false, false},
		{"invalid test setting", "true", "ca-pub-1234567890123456", "yes", "17-0.top", false, false},
		{"approved configuration", "true", "ca-pub-1234567890123456", "", "17-0.top", true, false},
		{"local test", "true", "ca-pub-1234567890123456", "true", "127.0.0.1:8080", true, true},
		{"no public test mode", "true", "ca-pub-1234567890123456", "true", "17-0.top", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("H5_ADS_ENABLED", tc.flag)
			t.Setenv("ADSENSE_CLIENT_ID", tc.client)
			t.Setenv("H5_ADS_TEST_MODE", tc.mock)
			mux := http.NewServeMux()
			registerUI(mux, "https://17-0.top", true)
			get := func(path string) *httptest.ResponseRecorder {
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, httptest.NewRequest("GET", "http://"+tc.host+path, nil))
				return w
			}
			w := get("/api/config")
			var config struct {
				Enabled bool   `json:"h5AdsEnabled"`
				Client  string `json:"adsenseClientId"`
				Test    bool   `json:"h5AdsTestMode"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &config); w.Code != 200 || err != nil || config.Enabled != tc.want || config.Test != tc.wantMock ||
				(tc.want && config.Client != tc.client) || (!tc.want && config.Client != "") || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("unexpected public config: %d %s (%v)", w.Code, w.Body.String(), err)
			}
			home, lobby := get("/"), get("/head-to-head")
			csp := home.Header().Get("Content-Security-Policy")
			nonce := regexp.MustCompile(`'nonce-([A-Za-z0-9+/=]+)'`).FindStringSubmatch(csp)
			if (nonce != nil) != tc.want || strings.Contains(lobby.Header().Get("Content-Security-Policy"), "strict-dynamic") ||
				strings.Contains(lobby.Body.String(), "/assets/h5-ads.js") || strings.Contains(lobby.Body.String(), "ad-footer-slot") ||
				!strings.Contains(home.Body.String(), `/assets/h5-ads.js?v=`) || strings.Contains(home.Body.String(), "googlesyndication.com") {
				t.Fatalf("unexpected SDK surface or policy: home %q; lobby %q", csp, lobby.Header())
			}
			if tc.want {
				for _, script := range regexp.MustCompile(`<script\b[^>]*>`).FindAllString(home.Body.String(), -1) {
					if !strings.Contains(script, `nonce="`+nonce[1]+`"`) {
						t.Fatalf("script missing matching nonce: %s", script)
					}
				}
				if get("/").Header().Get("Content-Security-Policy") == csp || home.Header().Get("Cache-Control") != "no-store" {
					t.Fatal("nonce policy must be fresh and not cacheable")
				}
			} else if csp != lobby.Header().Get("Content-Security-Policy") {
				t.Fatal("disabled home must retain the strict baseline policy")
			}
		})
	}
}

func TestH5AdsMockNeverEnablesOnRailway(t *testing.T) {
	t.Setenv("H5_ADS_ENABLED", "true")
	t.Setenv("ADSENSE_CLIENT_ID", "ca-pub-1234567890123456")
	t.Setenv("H5_ADS_TEST_MODE", "true")
	t.Setenv("RAILWAY_ENVIRONMENT_ID", "test-railway")
	mux := http.NewServeMux()
	registerUI(mux, "https://17-0.top", false)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost/api/config", nil))
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"h5AdsEnabled":false}` {
		t.Fatalf("unexpected Railway mock config: %d %s", w.Code, w.Body.String())
	}
}
