package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestHealthEndpoint(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		status       int
		body         string
	}{
		{http.MethodGet, "/healthz", http.StatusOK, "ok\n"},
		{http.MethodHead, "/healthz", http.StatusOK, ""},
		{http.MethodPost, "/healthz", http.StatusMethodNotAllowed, "Method Not Allowed\n"},
		{http.MethodGet, "/missing", http.StatusNotFound, "404 page not found\n"},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			res := httptest.NewRecorder()
			(&application{}).handler().ServeHTTP(res, httptest.NewRequest(tc.method, tc.path, nil))
			if res.Code != tc.status || res.Body.String() != tc.body {
				t.Fatalf("got (%d, %q), want (%d, %q)", res.Code, res.Body.String(), tc.status, tc.body)
			}
		})
	}
}

func TestListenAddr(t *testing.T) {
	for _, tc := range []struct{ port, want string }{
		{"", ":8080"}, {"9001", ":9001"}, {"65535", ":65535"},
		{"0", ""}, {"65536", ""}, {"http", ""}, {"+80", ""},
	} {
		t.Run(tc.port, func(t *testing.T) {
			addr, err := listenAddr(tc.port)
			if addr != tc.want || (err != nil) != (tc.want == "") {
				t.Fatalf("listenAddr(%q) = %q, %v; want %q (empty means an error)", tc.port, addr, err, tc.want)
			}
		})
	}
}

func TestStartupHealthFailsClosedWithMountOrSeedConfigured(t *testing.T) {
	mount := t.TempDir()
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, "catalog.json"), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, mount, seed string
	}{
		{"empty mount", mount, ""},
		{"corrupt mount", broken, ""},
		{"missing mount", filepath.Join(mount, "missing"), ""},
		{"broken local seed", "", filepath.Join(mount, "missing.json")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("RAILWAY_VOLUME_MOUNT_PATH", tc.mount)
			t.Setenv("CATALOG_SEED_PATH", tc.seed)
			t.Setenv("CATALOG_SEED_SHA256", "")
			app := startupHandler()
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				res := httptest.NewRecorder()
				app.ServeHTTP(res, httptest.NewRequest(method, "/healthz", nil))
				body := "catalog unavailable\n"
				if method == http.MethodHead {
					body = ""
				}
				if res.Code != http.StatusServiceUnavailable || res.Body.String() != body {
					t.Fatalf("%s: got (%d, %q), want (503, %q)", method, res.Code, res.Body.String(), body)
				}
			}
		})
	}
}
