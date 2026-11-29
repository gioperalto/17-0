package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/simulation"
)

func TestMatchmakingSharesRedisIngress(t *testing.T) {
	raw := os.Getenv("SEASON_QUEUE_TEST_REDIS_URL")
	if raw == "" {
		t.Skip("set SEASON_QUEUE_TEST_REDIS_URL")
	}
	t.Setenv("REDIS_URL", raw)
	t.Setenv("DATABASE_URL", accountTestDSN(t))
	t.Setenv("ONLINE_PLAY_ENABLED", "true")
	gameFixture(t)
	started, release := make(chan struct{}), make(chan struct{})
	app := loadApplication(nil)
	app.runSeason = func(d draft.State, seed [32]byte) (simulation.Season, error) {
		close(started)
		<-release
		return perfectSeason(d, seed)
	}
	mux, stop := app.onlineHandler(t.Context())
	defer stop()
	host := httptest.NewServer(mux)
	defer host.Close()
	_, cookie := h2hAccount(t, mux)
	_, sender := h2hAccount(t, mux)
	recipient, recipientCookie := h2hAccount(t, mux)
	invitation := h2hRequest[struct{ ID string }](t, mux, http.MethodPost, "/api/h2h/challenges", map[string]string{"handle": recipient.Handle}, sender, 201)
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	q := app.h2h.ingress
	if q == nil {
		t.Fatal("matchmaking has no shared ingress")
	}
	v, _ := postGame(t, host.URL, "pick", beforeFinalPick(t, host.URL), 200)
	if v["season_queue"] == nil {
		t.Fatal("solo enqueue failed")
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("solo did not claim worker")
	}
	response := make(chan int, 2)
	go func() { response <- accountRequest(mux, http.MethodPost, h2hQueuePath, nil, cookie).Code }()
	go func() {
		response <- accountRequest(mux, http.MethodPost, "/api/h2h/challenges/"+invitation.ID+"/accept", nil, recipientCookie).Code
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		select {
		case status := <-response:
			t.Fatalf("matchmaking bypassed busy worker: %d", status)
		default:
		}
		q.gate <- struct{}{}
		pending := q.pending
		q.unlock()
		if pending == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("matchmaking was not queued")
		}
		time.Sleep(5 * time.Millisecond)
	}
	var count int
	if err := app.accounts.db.QueryRowContext(context.Background(), `SELECT (SELECT count(*) FROM h2h_queue)+(SELECT count(*) FROM h2h_matches)`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("entered matchmaking before admission: %d %v", count, err)
	}
	close(release)
	for range 2 {
		select {
		case status := <-response:
			if status != 200 {
				t.Fatalf("admitted request returned %d", status)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("admitted request did not run")
		}
	}
	if err := app.accounts.db.QueryRow(`SELECT count(*) FROM h2h_matches WHERE NOT ranked`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("admitted challenge not committed: %d %v", count, err)
	}
	if err := app.accounts.db.QueryRow(`SELECT count(*) FROM h2h_queue`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("admitted join not committed: %d %v", count, err)
	}
}
