package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSignedAchievementShare(t *testing.T) {
	const origin = "https://example.test"
	key := shareKey{1}
	award := achievementCatalog[0]
	signed := signAchievements(key, origin, []achievement{award})
	if len(signed) != 1 || !strings.HasPrefix(signed[0].URL, origin+"/achievements/perfect?proof=") {
		t.Fatalf("unexpected signed award: %+v", signed)
	}
	u, err := url.Parse(signed[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	proof := u.Query().Get("proof")
	if next := signAchievements(key, origin, []achievement{award}); next[0].URL != signed[0].URL {
		t.Fatal("unstable share URL")
	}
	if unsigned := signAchievements(shareKey{}, origin, []achievement{award}); unsigned[0] != award {
		t.Fatal("disabled key removed or signed an award")
	}
	wrong := key.signature(sharePath("standard", 17))
	for _, tc := range []struct {
		name, target string
		key          shareKey
		code         int
	}{
		{"valid after fresh registration", u.RequestURI(), key, 200},
		{"unsigned", u.Path, key, 404},
		{"scorecard proof", u.Path + "?proof=" + wrong, key, 404},
		{"different achievement", "/achievements/pro?proof=" + proof, key, 404},
		{"unknown achievement", "/achievements/unknown?proof=" + proof, key, 404},
		{"noncanonical path", "/achievements/%70erfect?proof=" + proof, key, 404},
		{"duplicate proof", u.RequestURI() + "&proof=" + proof, key, 404},
		{"rotated key", u.RequestURI(), shareKey{2}, 404},
		{"disabled key", u.RequestURI(), shareKey{}, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mux := http.NewServeMux()
			registerShare(mux, origin, tc.key)
			registerAchievements(mux, origin, tc.key)
			w := httptest.NewRecorder()
			req := httptest.NewRequest("GET", "https://not-the-canonical.test"+tc.target, nil)
			mux.ServeHTTP(w, req)
			if w.Code != tc.code {
				t.Fatalf("status: %d; want %d", w.Code, tc.code)
			}
			if tc.code == 200 {
				for _, want := range []string{award.Name, award.Criteria, signed[0].URL, `name="robots" content="noindex"`, `property="og:title"`, "not the identity"} {
					if !strings.Contains(w.Body.String(), want) {
						t.Fatalf("missing %q in %s", want, w.Body.String())
					}
				}
				if strings.Contains(w.Body.String(), req.Host) {
					t.Fatal("untrusted host in share page")
				}
			} else if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("invalid share was cacheable")
			}
		})
	}
}
