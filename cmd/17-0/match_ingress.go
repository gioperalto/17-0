package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
)

func (api *h2hAPI) admitMatchmaking(ctx context.Context, work func()) bool {
	if api == nil {
		return false
	}
	q := api.ingress
	if q == nil {
		if api.requireIngress || ctx.Err() != nil {
			return false
		}
		work()
		return true
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	ready, done := make(chan struct{}), make(chan struct{})
	// The worker grants the slot but the request goroutine owns the SQL work
	// and response. A cancelled waiter cannot strand the worker or run later.
	job := func() *gameResults {
		select {
		case ready <- struct{}{}:
			<-done
		case <-ctx.Done():
		}
		return nil
	}
	if _, _, handled, busy := q.resolveJob(ctx, fmt.Sprintf("match-%x", nonce), 100000, job, true); !handled || busy {
		return false
	}
	select {
	case <-ctx.Done():
		return false
	case <-ready:
		defer close(done)
		if ctx.Err() != nil {
			return false
		}
		work()
		return true
	}
}

func matchmakingBusy(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "2")
	gameError(w, http.StatusServiceUnavailable, "matchmaking_busy")
}
