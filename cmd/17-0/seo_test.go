package main

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSearchDiscovery(t *testing.T) {
	for _, online := range []bool{false, true} {
		mux := http.NewServeMux()
		registerUI(mux, "https://preview.example", online)
		get := func(path string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", "https://preview.example"+path, nil))
			return w
		}
		robots := get("/robots.txt")
		if robots.Code != 200 || !strings.Contains(robots.Body.String(), "Sitemap: https://17-0.top/sitemap.xml") {
			t.Fatalf("robots: %d %s", robots.Code, robots.Body.String())
		}
		sm := get("/sitemap.xml")
		var sitemap struct {
			XMLName xml.Name `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
			URLs    []string `xml:"url>loc"`
		}
		if sm.Code != 200 || xml.Unmarshal(sm.Body.Bytes(), &sitemap) != nil {
			t.Fatalf("sitemap: %d %s", sm.Code, sm.Body.String())
		}
		want := []string{"https://17-0.top/"}
		if online {
			want = append(want, "https://17-0.top/head-to-head")
		}
		if strings.Join(sitemap.URLs, " ") != strings.Join(want, " ") {
			t.Fatalf("sitemap URLs: %v", sitemap.URLs)
		}
		home := get("/?utm_source=search")
		if !strings.Contains(home.Body.String(), `<title>17–0 | NFL History Draft Game</title>`) {
			t.Error("missing search-specific homepage title")
		}
		if online {
			lobby := get("/head-to-head?utm_source=search")
			if lobby.Header().Get("X-Robots-Tag") != "" || !strings.Contains(lobby.Body.String(), `<link rel="canonical" href="https://17-0.top/head-to-head">`) || !strings.Contains(lobby.Body.String(), `name="description"`) {
				t.Error("missing indexable lobby metadata")
			}
			profile := get("/head-to-head?player=example-player")
			if profile.Code != 200 || profile.Header().Get("X-Robots-Tag") != "noindex" {
				t.Error("profile should remain shareable without indexing the lobby shell as a player page")
			}
		}
	}
}
