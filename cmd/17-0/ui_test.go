package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDraftUIRoutes(t *testing.T) {
	app := (&application{}).handler()
	for _, tc := range []struct {
		path, mime, marker string
	}{
		{"/", "text/html", `name="viewport"`},
		{"/assets/draft.js", "text/javascript", "/api/draft/"},
		{"/assets/draft.css", "text/css", ".draft-board"},
		{"/assets/trophies.js", "text/javascript", "/api/achievements"},
		{"/assets/trophies.css", "text/css", ".trophy-panel"},
		{"/assets/bulma.min.css", "text/css", "bulma.io"},
		{"/assets/field.svg", "image/svg+xml", "<svg"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			for _, method := range []string{"GET", "HEAD"} {
				res := httptest.NewRecorder()
				app.ServeHTTP(res, httptest.NewRequest(method, tc.path, nil))
				if res.Code != 200 || !strings.HasPrefix(res.Header().Get("Content-Type"), tc.mime) {
					t.Fatalf("%s %s: got %d %v", method, tc.path, res.Code, res.Header())
				}
				if method == "GET" && !strings.Contains(res.Body.String(), tc.marker) || method == "HEAD" && res.Body.Len() != 0 {
					t.Fatalf("unexpected %s body", method)
				}
				if tc.path == "/" && !strings.Contains(res.Header().Get("Content-Security-Policy"), "connect-src 'self'") {
					t.Fatal("missing same-origin connect policy")
				}
				if tc.path == "/assets/bulma.min.css" && method == "GET" && fmt.Sprintf("%x", sha256.Sum256(res.Body.Bytes())) != "67fa26df1ca9e95d8f2adc7c04fa1b15fa3d24257470ebc10cc68b9aab914bee" {
					t.Fatal("unexpected Bulma artifact")
				}
			}
		})
	}
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/missing", 404}, {"GET", "/assets/", 404}, {"GET", "/assets/index.html", 404}, {"POST", "/", 405},
	} {
		res := httptest.NewRecorder()
		app.ServeHTTP(res, httptest.NewRequest(tc.method, tc.path, nil))
		if res.Code != tc.status {
			t.Errorf("%s %s: got %d, want %d", tc.method, tc.path, res.Code, tc.status)
		}
	}
}

func TestDraftUIReferencesContentVersionedAssets(t *testing.T) {
	app := (&application{}).handler()
	home := httptest.NewRecorder()
	app.ServeHTTP(home, httptest.NewRequest("GET", "/", nil))
	for _, path := range []string{"/assets/field.svg", "/assets/bulma.min.css", "/assets/draft.css", "/assets/draft.js", "/assets/trophies.css", "/assets/trophies.js"} {
		asset := httptest.NewRecorder()
		app.ServeHTTP(asset, httptest.NewRequest("GET", path, nil))
		sum := sha256.Sum256(asset.Body.Bytes())
		versioned := fmt.Sprintf("%s?v=%x", path, sum[:8])
		if !strings.Contains(home.Body.String(), `"`+versioned+`"`) || strings.Contains(home.Body.String(), `"`+path+`"`) {
			t.Errorf("home does not reference the current version of %s", path)
		}
		response := httptest.NewRecorder()
		app.ServeHTTP(response, httptest.NewRequest("GET", versioned, nil))
		if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), asset.Body.Bytes()) {
			t.Errorf("versioned asset %s differs from the embedded asset", versioned)
		}
	}
	if home.Header().Get("Cache-Control") != "no-cache" {
		t.Error("home document must be revalidated")
	}
}

func TestDraftUIUsesConfiguredAchievementShareOrigin(t *testing.T) {
	t.Setenv("PUBLIC_GAME_URL", "https://17-0.example/")
	res := httptest.NewRecorder()
	(&application{}).handler().ServeHTTP(res, httptest.NewRequest("GET", "https://alternate.example/", nil))
	if !strings.Contains(res.Body.String(), `<meta name="achievement-share-origin" content="https://17-0.example">`) {
		t.Fatal("Trophy Room must use the configured share origin, not the request host")
	}
}

func TestDraftResultsAreOptInOnTheBoard(t *testing.T) {
	res := httptest.NewRecorder()
	(&application{}).handler().ServeHTTP(res, httptest.NewRequest("GET", "/", nil))
	for _, marker := range []string{
		`<dialog id="results-dialog" aria-labelledby="results-title"`,
		`id="view-results" hidden`,
		`id="results-recap" hidden`,
	} {
		if !strings.Contains(res.Body.String(), marker) {
			t.Errorf("missing results UI entry: %s", marker)
		}
	}
}

func TestGamePairsIncludeCatalogNames(t *testing.T) {
	srv := httptest.NewServer(gameFixture(t))
	defer srv.Close()
	v, _ := postGame(t, srv.URL, "start", map[string]string{"mode": "pro"}, http.StatusOK)
	for _, axis := range []string{"franchise", "draw"} {
		if field := string(v[axis]); !strings.Contains(field, `"name":"Buffalo Bills"`) && !strings.Contains(field, `"name":"Miami Dolphins"`) {
			t.Errorf("%s did not include catalog identity: %s", axis, field)
		}
	}
	picked, _ := postGame(t, srv.URL, "pick", action(v, "slot", "QB"), http.StatusOK)
	if !strings.Contains(string(picked["roster"]), `"draw":`+string(v["draw"])) {
		t.Fatal("pick did not retain named historical draw")
	}
}
