package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/seasonqueue"
	"github.com/gioperalto/17-0/internal/simulation"
)

func queueFixture(t *testing.T, raw, mount string, runner seasonRunner) string {
	t.Helper()
	gameFixture(t)
	index, err := catalog.Load("", os.Getenv("CATALOG_SEED_PATH"), os.Getenv("CATALOG_SEED_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	api, err := newGameAPI(index)
	if err != nil {
		t.Fatal(err)
	}
	api.runSeason = runner
	api.configureSeasonQueue(raw, mount, false)
	mux := http.NewServeMux()
	registerGame(mux, api)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server.URL
}

func perfectSeason(draft.State, [32]byte) (simulation.Season, error) {
	return simulation.Simulate([17]float64{}, nil, func(int, []string) float64 { return 1 })
}

func beforeFinalPick(t *testing.T, host string) map[string]any {
	t.Helper()
	v, _ := postGame(t, host, "start", map[string]string{"mode": "pro"}, 200)
	if v["season_queue"] != nil {
		t.Fatal("queued before completing draft")
	}
	assertGameError(t, host, "results", action(v, "", "token-only"), 400, "invalid_json")
	for i, slot := range gameSlots {
		req := action(v, "slot", slot.name)
		if i == len(gameSlots)-1 {
			return req
		}
		v, _ = postGame(t, host, "pick", req, 200)
		if v["season_queue"] != nil {
			t.Fatal("queued before completing draft")
		}
	}
	t.Fatal("no final pick")
	return nil
}

func TestQueueUnavailableKeepsSynchronousResults(t *testing.T) {
	// Closed local listener: no dependency on an installed Redis.
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	raw := "redis://" + l.Addr().String()
	l.Close()
	host := queueFixture(t, raw, "", perfectSeason)
	req := beforeFinalPick(t, host)
	assertGameError(t, host, "results", map[string]any{"token": req["token"]}, 409, "draft_incomplete")
	v, _ := postGame(t, host, "pick", req, 200)
	if v["season_queue"] != nil || v["results"] == nil {
		t.Fatal("failed to fall back synchronously")
	}
}

func awaitResults(t *testing.T, host string, token string) string {
	t.Helper()
	until := time.Now().Add(3 * time.Second)
	for time.Now().Before(until) {
		got, _ := postGame(t, host, "results", map[string]string{"token": token}, 200)
		if got["results"] != nil {
			return string(got["results"])
		}
		if got["season_queue"] == nil {
			t.Fatal("neither queued nor complete")
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("season not finished")
	return ""
}

func TestRealRedisQueueHTTPDedupAndRestart(t *testing.T) {
	raw := os.Getenv("SEASON_QUEUE_TEST_REDIS_URL")
	if raw == "" {
		t.Skip("set SEASON_QUEUE_TEST_REDIS_URL")
	}
	mount := t.TempDir()
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	var runs atomic.Int32
	run := func(s draft.State, seed [32]byte) (simulation.Season, error) {
		runs.Add(1)
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		return simulation.Simulate(simulation.OutcomeDraws(seed), nil, func(int, []string) float64 { return .60 })
	}
	host := queueFixture(t, raw, mount, run)
	req := beforeFinalPick(t, host)
	v, _ := postGame(t, host, "pick", req, 200)
	if string(v["season_queue"]) != `{"state":"waiting","rank":1,"total":1}` || v["results"] != nil {
		t.Fatalf("initial queue snapshot: %s", v["season_queue"])
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not claim")
	}
	var token string
	if err := json.Unmarshal(v["token"], &token); err != nil {
		t.Fatal(err)
	}
	retry, _ := postGame(t, host, "pick", req, 200)
	if string(retry["season_queue"]) != `{"state":"processing"}` {
		t.Fatalf("retry showed rank after claim: %s", retry["season_queue"])
	}
	assertGameError(t, host, "results", map[string]string{"token": token + "x"}, 400, "invalid_token")
	close(release)
	expected := awaitResults(t, host, token)
	if runs.Load() != 1 {
		t.Fatalf("ran %d times", runs.Load())
	}
	restarted := queueFixture(t, raw, mount, run)
	if got := awaitResults(t, restarted, token); got != expected || runs.Load() != 2 {
		t.Fatalf("restart did not reconstruct identical result")
	}
}

func TestRealRedisAcceptedWorkSurvivesNamespaceLoss(t *testing.T) {
	raw := os.Getenv("SEASON_QUEUE_TEST_REDIS_URL")
	if raw == "" {
		t.Skip("set SEASON_QUEUE_TEST_REDIS_URL")
	}
	q, err := newResultQueue(raw, false)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	started := make(chan struct{})
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	if snapshot, _, _, _ := q.resolve(ctx, "running", 10, func() *gameResults {
		close(started)
		<-release
		return &gameResults{Wins: 17}
	}); snapshot == nil {
		t.Fatal("initial enqueue failed")
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not begin")
	}
	if snapshot, _, _, _ := q.resolve(ctx, "accepted", 10, func() *gameResults { return &gameResults{Wins: 16} }); snapshot == nil {
		t.Fatal("second enqueue failed")
	}
	// Simulate losing all pending Redis entries while work is in progress,
	// equivalent to a Redis restart without persistence for this namespace.
	empty, err := seasonqueue.New(raw, fmt.Sprintf("empty-test-%d", time.Now().UnixNano()), false)
	if err != nil {
		t.Fatal(err)
	}
	q.gate <- struct{}{}
	q.store = empty
	q.unlock()
	if snapshot, _, _, _ := q.resolve(ctx, "accepted", 10, nil); snapshot == nil || snapshot.State != "processing" || snapshot.Rank != 0 {
		t.Fatalf("false rank after loss: %+v", snapshot)
	}
	close(release)
	until := time.Now().Add(2 * time.Second)
	for time.Now().Before(until) {
		if _, result, _, _ := q.resolve(ctx, "accepted", 10, nil); result != nil {
			if result.Wins != 16 {
				t.Fatal("wrong result")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("accepted work lost after Redis lost its namespace")
}

func TestSharedQueueRecoversWithSoloBacklog(t *testing.T) {
	raw := os.Getenv("SEASON_QUEUE_TEST_REDIS_URL")
	if raw == "" {
		t.Skip("set SEASON_QUEUE_TEST_REDIS_URL")
	}
	q, err := newResultQueue(raw, false)
	if err != nil {
		t.Fatal(err)
	}
	q.shared = true
	// Start in fallback while Redis is reachable again. Hold the active solo
	// job so recovery cannot depend on the worker reaching an idle state.
	q.store, q.retryAt = nil, time.Now().Add(time.Hour)
	ctx := context.Background()
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	started := make(chan struct{})
	if _, _, handled, _ := q.resolve(ctx, "running", 0, func() *gameResults {
		close(started)
		<-release
		return nil
	}); !handled {
		t.Fatal("solo fallback not admitted")
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("solo worker did not start")
	}
	order := make(chan string, seasonqueue.Capacity)
	for i := 0; i < seasonqueue.Capacity-2; i++ {
		if _, _, handled, _ := q.resolve(ctx, fmt.Sprintf("local-%d", i), 0, func() *gameResults {
			order <- "fallback"
			return nil
		}); !handled {
			t.Fatal("solo backlog not admitted")
		}
	}
	q.gate <- struct{}{}
	q.retryAt = time.Time{}
	q.unlock()
	status, _, handled, busy := q.resolveJob(ctx, "online", 0, func() *gameResults {
		order <- "redis"
		return nil
	}, true)
	if !handled || busy || status == nil || status.State != "waiting" {
		t.Fatal("Redis recovery did not admit online work with solo backlog")
	}
	if _, _, handled, busy := q.resolveJob(ctx, "overflow", 0, nil, true); handled || !busy {
		t.Fatal("Redis recovery bypassed shared capacity")
	}
	q.resolve(ctx, "local-0", 0, nil)
	q.gate <- struct{}{}
	connected := q.store != nil
	q.unlock()
	if !connected {
		t.Fatal("polling a fallback job disconnected the recovered namespace")
	}
	select {
	case got := <-order:
		t.Fatalf("%s work bypassed the active solo job", got)
	default:
	}
	close(release)
	for _, want := range []string{"fallback", "redis"} {
		select {
		case got := <-order:
			if got != want {
				t.Fatalf("next work = %s, want %s", got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("%s work did not make progress", want)
		}
	}
}

func TestCanceledQueueRequestDoesNotDisconnectRedis(t *testing.T) {
	raw := os.Getenv("SEASON_QUEUE_TEST_REDIS_URL")
	if raw == "" {
		t.Skip("set SEASON_QUEUE_TEST_REDIS_URL")
	}
	q, err := newResultQueue(raw, false)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for i := 0; i < 32; i++ {
		if _, _, handled, _ := q.resolveJob(ctx, "canceled", 0, nil, true); handled {
			t.Fatal("canceled request was admitted")
		}
	}
	if _, _, handled, busy := q.resolveJob(context.Background(), "live", 0, func() *gameResults { return nil }, true); !handled || busy {
		t.Fatal("caller cancellation disrupted the next admission")
	}
}

func TestSeasonQueuePriorityUsesRawComponents(t *testing.T) {
	x, y := 85.0, 65.0
	roster := []gameSlot{{Pick: &gamePick{Player: gamePlayer{Rating: &x}}}, {Pick: &gamePick{Player: gamePlayer{Rating: &y}}}}
	for _, tc := range []struct {
		franchise float64
		want      int
	}{{64.7, 139700}, {50, 125000}} {
		if got := seasonPriority(roster, tc.franchise); got != tc.want {
			t.Fatal(fmt.Sprintf("priority %d, want %d", got, tc.want))
		}
	}
}
