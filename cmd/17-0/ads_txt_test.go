package main

import (
	"mime"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAdsTxt(t *testing.T) {
	t.Setenv("H5_ADS_ENABLED", "false")
	mux := http.NewServeMux()
	registerUI(mux, "https://17-0.top", false)
	const record = "google.com, pub-1099312528542447, DIRECT, f08c47fec0942fa0\n"
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		t.Run(method, func(t *testing.T) {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(method, "https://17-0.top/ads.txt", nil))
			kind, _, err := mime.ParseMediaType(w.Header().Get("Content-Type"))
			if w.Code != http.StatusOK || err != nil || kind != "text/plain" {
				t.Fatalf("expected 200 text/plain, got %d %q", w.Code, w.Header().Get("Content-Type"))
			}
			want := record
			if method == http.MethodHead {
				want = ""
			}
			if got := w.Body.String(); got != want {
				t.Fatalf("body = %q, want %q", got, want)
			}
		})
	}
}
