package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestPresenceOriginBehindTLSProxy(t *testing.T) {
	for _, tc := range []struct {
		name, host, origin, site string
		want                     int
	}{
		{"configured HTTPS", "game.example", "https://game.example", "", 401},
		{"unconfigured HTTPS", "other.example", "https://other.example", "", 403},
		{"mismatched host", "other.example", "https://game.example", "", 403},
		{"foreign origin", "game.example", "https://other.example", "", 403},
		{"cross site", "game.example", "https://game.example", "cross-site", 403},
		{"missing origin", "game.example", "", "", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "http://"+tc.host+"/api/h2h/presence", nil)
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if tc.site != "" {
				r.Header.Set("Sec-Fetch-Site", tc.site)
			}
			w := httptest.NewRecorder()
			presenceByMode(t.Context(), "https://game.example", func(*http.Request) (string, bool) { return "", false })(w, r)
			if w.Code != tc.want {
				t.Fatalf("response %d, want %d", w.Code, tc.want)
			}
		})
	}
}

func TestPresenceCountsAccountsNotTabs(t *testing.T) {
	srv := httptest.NewServer(presenceByMode(t.Context(), "https://game.example", func(r *http.Request) (string, bool) {
		id := sessionToken(r)
		return id, id == "first" || id == "second"
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	dial := func(token, origin, mode string, want int) *websocket.Conn {
		headers := http.Header{"Origin": {origin}}
		if token != "" {
			headers.Set("Cookie", accountCookie+"="+token)
		}
		c, res, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"?mode="+mode, &websocket.DialOptions{HTTPHeader: headers})
		if res == nil || res.StatusCode != want || (err == nil) != (want == http.StatusSwitchingProtocols) {
			t.Fatalf("upgrade: want %d, got %v (%v)", want, res, err)
		}
		if c != nil {
			t.Cleanup(func() { _ = c.CloseNow() })
		}
		return c
	}
	count := func(c *websocket.Conn, want int) {
		var payload struct {
			Online int `json:"online"`
		}
		if err := wsjson.Read(ctx, c, &payload); err != nil || payload.Online != want {
			t.Fatalf("online = %d, want %d, err=%v", payload.Online, want, err)
		}
	}
	dial("", srv.URL, "standard", 401)
	dial("first", "https://foreign.example", "standard", 403)
	dial("first", srv.URL, "invalid", 400)
	a := dial("first", srv.URL, "standard", 101)
	defer a.CloseNow()
	count(a, 1)
	pro := dial("second", srv.URL, "pro", 101)
	defer pro.CloseNow()
	count(pro, 1)
	tab := dial("first", srv.URL, "standard", 101)
	defer tab.CloseNow()
	count(tab, 1)
	b := dial("second", srv.URL, "standard", 101)
	defer b.CloseNow()
	count(a, 2)
	count(tab, 2)
	count(b, 2)
	_ = a.CloseNow()
	_ = tab.CloseNow()
	count(b, 1)
}
