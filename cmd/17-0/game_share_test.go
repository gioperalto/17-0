package main

import (
	"html"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestConfiguredShareOrigin(t *testing.T) {
	t.Setenv("RAILWAY_PUBLIC_DOMAIN", "service.up.railway.app")
	for _, tc := range []struct{ value, want string }{
		{"https://17-0.top", "https://17-0.top"},
		{"https://17-0.top/", "https://17-0.top"},
		{"", "https://service.up.railway.app"},
		{"http://17-0.top", "https://service.up.railway.app"},
		{"https://17-0.top/path", "https://service.up.railway.app"},
		{"https://17-0.top?query=1", "https://service.up.railway.app"},
		{"https://user@17-0.top", "https://service.up.railway.app"},
		{"https://17-0.top:8080", "https://service.up.railway.app"},
	} {
		t.Setenv("PUBLIC_GAME_URL", tc.value)
		if got := shareOrigin(); got != tc.want {
			t.Errorf("PUBLIC_GAME_URL %q: got %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestLoopbackShareOrigin(t *testing.T) {
	t.Setenv("PUBLIC_GAME_URL", "")
	t.Setenv("RAILWAY_PUBLIC_DOMAIN", "")
	t.Setenv("RAILWAY_ENVIRONMENT_ID", "")

	for _, tc := range []struct{ port, want string }{
		{"80", "http://127.0.0.1"},
		{"080", "http://127.0.0.1"},
		{"8080", "http://127.0.0.1:8080"},
	} {
		t.Setenv("PORT", tc.port)
		if got := shareOrigin(); got != tc.want {
			t.Errorf("PORT %q: got %q, want %q", tc.port, got, tc.want)
		}
	}
}

func TestShareRecordGrade(t *testing.T) {
	grades := []string{"F", "F", "F", "F", "F", "D", "D", "C", "C", "C", "B", "B", "A", "A", "A", "A", "S", "S+"}
	for wins, want := range grades {
		grade, _ := resultGrade(wins)
		if grade != want {
			t.Fatalf("%d wins: %q != %q", wins, grade, want)
		}
	}
}

func TestUnsignedShareRetired(t *testing.T) {
	mux := http.NewServeMux()
	registerShare(mux, "https://example.test", shareKey{1})
	for suffix, want := range map[string]int{"": http.StatusFound, "/card.png": http.StatusNotFound} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/share/pro/17"+suffix, nil))
		if w.Code != want || (suffix == "" && w.Header().Get("Location") != "/") {
			t.Errorf("unsigned route %q: status %d, location %q", suffix, w.Code, w.Header().Get("Location"))
		}
	}
}

func TestShareCardAndMetadata(t *testing.T) {
	mux := http.NewServeMux()
	const origin = "https://17-0-production-3fa30efe.up.railway.app"
	key := shareKey{1}
	generated := time.Date(2026, time.November, 28, 1, 23, 45, 0, time.FixedZone("EST", -5*3600))
	registerShare(mux, origin, key)
	for _, mode := range []string{"standard", "pro"} {
		share := makeResultShare(key, origin, mode, 17, generated)
		if share == nil || *share != *makeResultShare(key, origin, mode, 17, generated) {
			t.Fatal("same result and timestamp did not reuse the URL")
		}
		intent, err := url.Parse(share.Intent)
		if err != nil || intent.Host != "x.com" || intent.Query().Get("url") != share.URL {
			t.Fatal("wrong compose destination")
		}
		path := strings.TrimPrefix(share.URL, origin)
		stamp := strconv.FormatInt(generated.Unix(), 10)
		later := makeResultShare(key, origin, mode, 17, generated.Add(time.Second))
		if later == nil || later.URL == share.URL {
			t.Fatal("different finish time must produce its own link")
		}
		legacy := sharePath(mode, 17) + "/" + key.signature(sharePath(mode, 17))
		legacyResp := httptest.NewRecorder()
		mux.ServeHTTP(legacyResp, httptest.NewRequest("GET", legacy, nil))
		if legacyResp.Code != 200 || strings.Contains(legacyResp.Body.String(), "<time") {
			t.Fatal("legacy scorecard must work without an invented time")
		}
		other := "pro"
		if mode == other {
			other = "standard"
		}
		for _, tampered := range []string{strings.Replace(path, "/17/", "/16/", 1), strings.Replace(path, "/"+mode+"/", "/"+other+"/", 1), path + "a", strings.Replace(path, "/"+stamp+".", "/"+strconv.FormatInt(generated.Unix()+1, 10)+".", 1)} {
			for _, suffix := range []string{"", "/card.png"} {
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, httptest.NewRequest("GET", tampered+suffix, nil))
				if w.Code != 404 {
					t.Fatalf("modified %s returned %d", suffix, w.Code)
				}
			}
		}
		req := httptest.NewRequest("GET", "http://untrusted.example"+path, nil)
		req.Header.Set("X-Forwarded-Host", "other.example")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		for _, want := range []string{origin + path, origin + path + "/card.png", `name="robots" content="noindex"`, `name="twitter:card" content="summary_large_image"`, `property="og:image:type" content="image/png"`, "17–0", "S+", "Verified result", `<time datetime="2026-11-28T06:23:45Z">Saturday, November 28, 2026 at 06:23:45 UTC</time>`, `class="button primary" href="/"`, `/assets/bulma.min.css?v=`, `/assets/draft.css?v=`} {
			if w.Code != 200 || !strings.Contains(html.UnescapeString(w.Body.String()), want) || strings.Contains(w.Body.String(), ".example") {
				t.Fatalf("metadata missing %q (status %d)", want, w.Code)
			}
		}
		img := httptest.NewRecorder()
		mux.ServeHTTP(img, httptest.NewRequest("GET", path+"/card.png", nil))
		decoded, err := png.Decode(img.Body)
		if err != nil || img.Header().Get("Content-Type") != "image/png" || decoded.Bounds().Dx() != 1200 || decoded.Bounds().Dy() != 630 {
			t.Fatalf("bad card: %v", err)
		}
	}
	for _, path := range []string{"/share/pro/18", "/share/pro/01", "/share/hard/17", "/share/pro/17?token=ignored", "/share/pro/17/card.png?x=y"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 {
			t.Errorf("%s: got %d", path, w.Code)
		}
	}
}

func TestShareKeySurvivesRestartWithoutSharingDraftKey(t *testing.T) {
	mount := t.TempDir()
	first, err := loadShareKey(mount, true)
	if err != nil || first == (shareKey{}) {
		t.Fatalf("first setup: %v", err)
	}
	again, err := loadShareKey(mount, true)
	if err != nil || first != again {
		t.Fatalf("restart: %v", err)
	}
	draftKey, err := loadQueueSigningKey(mount)
	if err != nil || draftKey == first {
		t.Fatalf("draft key must be separate: %v", err)
	}
	if _, err := loadShareKey("", true); err == nil {
		t.Fatal("Railway must not silently use a temporary key")
	}
	mux := http.NewServeMux()
	registerShare(mux, "https://example.test", shareKey{})
	w := httptest.NewRecorder()
	card := makeResultShare(first, "https://example.test", "standard", 16, time.Now())
	mux.ServeHTTP(w, httptest.NewRequest("GET", card.URL, nil))
	if w.Code != 404 {
		t.Fatalf("missing signing key returned %d", w.Code)
	}
}
