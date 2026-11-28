package main

import (
	"html"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShareRecordGrade(t *testing.T) {
	grades := []string{"F", "F", "F", "F", "F", "D", "D", "C", "C", "C", "B", "B", "A", "A", "A", "A", "S", "S+"}
	for wins, want := range grades {
		grade, _ := resultGrade(wins)
		if grade != want {
			t.Fatalf("%d wins: %q != %q", wins, grade, want)
		}
	}
}

func TestShareCardAndMetadata(t *testing.T) {
	mux := http.NewServeMux()
	const origin = "https://17-0-production-3fa30efe.up.railway.app"
	registerShare(mux, origin)
	for _, mode := range []string{"standard", "pro"} {
		path := "/share/" + mode + "/17"
		req := httptest.NewRequest("GET", "http://untrusted.example"+path, nil)
		req.Header.Set("X-Forwarded-Host", "other.example")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		for _, want := range []string{origin + path, origin + path + "/card.png", `name="twitter:card" content="summary_large_image"`, `property="og:image:type" content="image/png"`, "17–0", "S+"} {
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
