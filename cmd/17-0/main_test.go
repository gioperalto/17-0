package main

import (
	"net/http"
	"net/http/httptest"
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
			newHandler().ServeHTTP(res, httptest.NewRequest(tc.method, tc.path, nil))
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
