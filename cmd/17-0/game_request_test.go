package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGameRequestBoundaries(t *testing.T) {
	h := gameFixture(t)
	for _, tc := range []struct {
		name, method, path, origin, site, media, body string
		status                                        int
		code                                          string
	}{
		{"foreign origin", "POST", "start", "https://other.test", "", "application/json", `{"mode":"pro"}`, 403, "cross_origin"},
		{"sibling origin", "POST", "start", "", "same-site", "application/json", `{"mode":"pro"}`, 403, "cross_origin"},
		{"null origin", "POST", "start", "null", "", "application/json", `{"mode":"pro"}`, 403, "cross_origin"},
		{"foreign scheme", "POST", "start", "http://draft.test", "", "application/json", `{"mode":"pro"}`, 403, "cross_origin"},
		{"mismatched origin", "POST", "start", "https://other.test", "same-origin", "application/json", `{"mode":"pro"}`, 403, "cross_origin"},
		{"same origin", "POST", "start", "https://draft.test", "same-origin", "application/json", `{"mode":"pro"}`, 200, ""},
		{"preflight", "OPTIONS", "pick", "https://other.test", "cross-site", "", ``, 405, "method_not_allowed"},
		{"wrong media", "POST", "start", "", "", "text/plain", `{"mode":"pro"}`, 415, "json_required"},
		{"incomplete", "POST", "start", "", "", "application/json", `{"mode":`, 400, "invalid_json"},
		{"trailing value", "POST", "start", "", "", "application/json", `{"mode":"pro"}{}`, 400, "invalid_json"},
		{"unknown mode", "POST", "start", "", "", "application/json", `{"mode":"other"}`, 400, "invalid_mode"},
		{"large body", "POST", "start", "", "", "application/json", `{"mode":"pro"}` + strings.Repeat(" ", 8192), 413, "body_too_large"},
		{"missing token", "POST", "pick", "", "", "application/json", `{"slot":"QB"}`, 400, "invalid_token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "https://draft.test/api/draft/"+tc.path, strings.NewReader(tc.body))
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if tc.site != "" {
				r.Header.Set("Sec-Fetch-Site", tc.site)
			}
			r.Header.Set("Content-Type", tc.media)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status || (tc.code != "" && w.Body.String() != `{"error":"`+tc.code+`"}`+"\n") {
				t.Fatalf("got %d: %s; want %d %s", w.Code, w.Body, tc.status, tc.code)
			}
			if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatalf("unexpected headers: %v", w.Header())
			}
			if tc.status == http.StatusMethodNotAllowed && w.Header().Get("Allow") != http.MethodPost {
				t.Fatal("missing Allow: POST")
			}
		})
	}
}

func TestGameUnavailableInCatalogFreeDevelopment(t *testing.T) {
	h := (&application{}).handler()
	for path, want := range map[string]int{"start": 503, "pick": 503, "reroll": 503} {
		req := httptest.NewRequest(http.MethodPost, "/api/draft/"+path, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want || w.Body.String() != "{\"error\":\"draft_unavailable\"}\n" {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("healthz: %d", w.Code)
	}
}
