package main

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// Presence is ephemeral and lives in the single online app replica.
type presence struct {
	mu        sync.Mutex
	players   map[string]int
	listeners map[chan struct{}]struct{}
}

func newPresence() *presence {
	return &presence{players: make(map[string]int), listeners: make(map[chan struct{}]struct{})}
}

// Each mode has a separate subscription and set of connected accounts.
func presenceByMode(lifetime context.Context, canonicalOrigin string, current func(*http.Request) (string, bool)) http.HandlerFunc {
	standard := newPresence().handler(lifetime, canonicalOrigin, current)
	pro := newPresence().handler(lifetime, canonicalOrigin, current)
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("mode") {
		case "", "standard":
			standard(w, r)
		case "pro":
			pro(w, r)
		default:
			gameError(w, http.StatusBadRequest, "invalid_mode")
		}
	}
}

func (p *presence) notify() {
	for ch := range p.listeners {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (p *presence) join(id string) (chan struct{}, func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.listeners) >= 1024 || p.players[id] >= 8 {
		return nil, nil
	}
	ch := make(chan struct{}, 1)
	p.listeners[ch] = struct{}{}
	p.players[id]++
	if p.players[id] == 1 {
		p.notify()
	} else {
		ch <- struct{}{}
	}
	return ch, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(p.listeners, ch)
		p.players[id]--
		if p.players[id] == 0 {
			delete(p.players, id)
			p.notify()
		}
	}
}

func (p *presence) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.players)
}

func (p *presence) handler(lifetime context.Context, canonicalOrigin string, current func(*http.Request) (string, bool)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		origins := r.Header.Values("Origin")
		// Some browsers omit Fetch Metadata on WebSocket upgrades. Behind
		// TLS termination, only the server-configured HTTPS origin may match
		// without it, and only when the request has that same Host.
		canonical := len(origins) == 1 && origins[0] == canonicalOrigin &&
			canonicalOrigin == "https://"+r.Host && r.Header.Get("Sec-Fetch-Site") == ""
		if len(origins) != 1 || (!sameGameOrigin(r) && !canonical) {
			gameError(w, 403, "cross_origin")
			return
		}
		id, ok := current(r)
		if !ok {
			gameError(w, 401, "not_signed_in")
			return
		}
		socket, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer socket.CloseNow()
		updates, leave := p.join(id)
		if leave == nil {
			_ = socket.Close(websocket.StatusTryAgainLater, "presence is busy")
			return
		}
		defer leave()
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		stop := context.AfterFunc(lifetime, cancel)
		defer stop()
		socket.SetReadLimit(1024)
		ctx = socket.CloseRead(ctx)
		tick := time.NewTicker(25 * time.Second)
		defer tick.Stop()
		last := -1
		for {
			select {
			case <-ctx.Done():
				return
			case <-updates:
				count := p.count()
				if count == last {
					continue
				}
				write, done := context.WithTimeout(ctx, 5*time.Second)
				err := wsjson.Write(write, socket, struct {
					Online int `json:"online"`
				}{count})
				done()
				if err != nil {
					return
				}
				last = count
			case <-tick.C:
				if who, ok := current(r.WithContext(ctx)); !ok || who != id {
					return
				}
				ping, done := context.WithTimeout(ctx, 5*time.Second)
				err := socket.Ping(ping)
				done()
				if err != nil {
					return
				}
			}
		}
	}
}
