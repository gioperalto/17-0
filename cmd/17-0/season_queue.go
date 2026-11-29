package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"math"
	"time"

	"github.com/gioperalto/17-0/internal/catalog"
	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/seasonqueue"
)

const queueCacheLimit = 128
const queueResultTTL = 90 * time.Second
const redisBackoff = time.Second

type seasonQueueStatus struct {
	State string `json:"state"`
	Rank  int    `json:"rank,omitempty"`
	Total int    `json:"total,omitempty"`
}

type queueJob struct {
	work    func() *gameResults
	created time.Time
	store   *seasonqueue.Store // nil for fallback work
	running bool
	done    bool
	results *gameResults
	expires time.Time
}

type resultQueue struct {
	// The gate protects the local owner state and serializes Redis operations
	// with claims. No simulation or recap generation is done under the gate.
	gate      chan struct{}
	store     *seasonqueue.Store
	makeStore func() *seasonqueue.Store
	retryAt   time.Time
	jobs      map[string]*queueJob
	worker    bool
	pending   int
	sweeping  bool
	shared    bool
}

func newResultQueue(raw string, railway bool) (*resultQueue, error) {
	makeStore := func() *seasonqueue.Store {
		var nonce [16]byte
		rand.Read(nonce[:])
		store, _ := seasonqueue.New(raw, fmt.Sprintf("%x", nonce), railway)
		return store
	}
	store := makeStore()
	if store == nil {
		return nil, seasonqueue.ErrConfig
	}
	return &resultQueue{store: store, makeStore: makeStore, gate: make(chan struct{}, 1), jobs: make(map[string]*queueJob)}, nil
}

func (q *resultQueue) unlock() { <-q.gate }

// rotate drops the broken namespace. Accepted work stays with the local owner
// and is drained by the bounded worker even if Redis lost or applied a command.
func (q *resultQueue) rotate() {
	q.store = nil
	q.retryAt = time.Now().Add(redisBackoff)
	log.Print("season queue Redis command failed; temporarily using local results")
}

// resolve reports a snapshot or a cached result; handled=false routes a new
// draft through the synchronous, concurrency-limited compatibility path.
func (q *resultQueue) resolve(ctx context.Context, id string, priority int, work func() *gameResults) (status *seasonQueueStatus, results *gameResults, handled, busy bool) {
	return q.resolveJob(ctx, id, priority, work, false)
}

func (q *resultQueue) resolveJob(ctx context.Context, id string, priority int, work func() *gameResults, requireRedis bool) (status *seasonQueueStatus, results *gameResults, handled, busy bool) {
	wait, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	select {
	case q.gate <- struct{}{}:
	case <-wait.Done():
		return nil, nil, false, true
	}
	defer q.unlock()
	if wait.Err() != nil {
		return nil, nil, false, true
	}
	// Once a command starts, reconcile its reply even if the caller leaves.
	// Store bounds each command independently; an admitted match callback
	// still checks the original request context before doing any SQL work.
	redisCtx := context.WithoutCancel(ctx)
	now := time.Now()
	var oldestDone string
	for key, j := range q.jobs {
		if j.done {
			if !now.Before(j.expires) {
				delete(q.jobs, key)
				continue
			}
			if oldestDone == "" || j.expires.Before(q.jobs[oldestDone].expires) {
				oldestDone = key
			}
		}
	}
	if j := q.jobs[id]; j != nil {
		if j.done {
			return nil, j.results, true, false
		}
		if !j.running && q.store != nil && j.store == q.store {
			rank, total, err := q.store.Rank(redisCtx, id)
			if err == nil && rank > 0 {
				return &seasonQueueStatus{State: "waiting", Rank: rank, Total: total}, nil, true, false
			}
			// A Redis restart or entry expiry is handled by the existing owner.
			q.rotate()
		}
		return &seasonQueueStatus{State: "processing"}, nil, true, false
	}
	if q.pending >= seasonqueue.Capacity {
		return nil, nil, false, true
	}
	if q.store == nil && !now.Before(q.retryAt) {
		q.store = q.makeStore()
	}
	status = &seasonQueueStatus{State: "processing"}
	if q.store != nil {
		rank, total, err := q.store.Enqueue(redisCtx, id, priority)
		if err == seasonqueue.ErrFull {
			return nil, nil, false, true
		}
		if err != nil || rank == 0 {
			q.rotate()
		} else {
			status = &seasonQueueStatus{State: "waiting", Rank: rank, Total: total}
		}
	}
	if q.store == nil && (requireRedis || !q.shared) {
		return nil, nil, false, false
	}
	if len(q.jobs) >= queueCacheLimit && oldestDone != "" {
		delete(q.jobs, oldestDone)
	}
	q.jobs[id] = &queueJob{work: work, created: now, store: q.store}
	q.pending++
	if !q.worker {
		q.worker = true
		go q.drain()
	}
	return status, nil, true, false
}

func (q *resultQueue) drain() {
	redisTurn := false
	for {
		q.gate <- struct{}{}
		if q.pending == 0 {
			q.worker = false
			q.unlock()
			return
		}
		var job, oldest, oldestFallback *queueJob
		var redisPending bool
		for _, candidate := range q.jobs {
			if candidate.done || candidate.running {
				continue
			}
			if oldest == nil || candidate.created.Before(oldest.created) {
				oldest = candidate
			}
			if q.store != nil && candidate.store == q.store {
				redisPending = true
			} else if oldestFallback == nil || candidate.created.Before(oldestFallback.created) {
				oldestFallback = candidate
			}
		}
		// Alternate while both groups are waiting. Redis retains its own
		// ordering, but continuous Redis arrivals cannot starve older work.
		if redisPending && oldestFallback != nil && !redisTurn {
			job = oldestFallback
			redisTurn = true
		} else if redisPending {
			redisTurn = false
			id, err := q.store.Claim(context.Background())
			if err == nil && id != "" {
				job = q.jobs[id]
			}
			if job == nil || job.done || job.running || job.store != q.store {
				job = nil
				q.rotate()
			}
		}
		if job == nil {
			job = oldest
		}
		job.running = true
		work := job.work
		job.work = nil
		q.unlock()
		result := work()
		q.gate <- struct{}{}
		job.results = result
		job.done = true
		job.running = false
		job.expires = time.Now().Add(queueResultTTL)
		if result == nil {
			job.expires = time.Now().Add(time.Second)
		}
		q.pending--
		if !q.sweeping {
			q.sweeping = true
			time.AfterFunc(queueResultTTL, q.sweep)
		}
		q.unlock()
	}
}

func (q *resultQueue) sweep() {
	q.gate <- struct{}{}
	defer q.unlock()
	var next time.Time
	now := time.Now()
	for id, j := range q.jobs {
		if !j.done {
			continue
		}
		if !now.Before(j.expires) {
			delete(q.jobs, id)
			continue
		}
		if next.IsZero() || j.expires.Before(next) {
			next = j.expires
		}
	}
	if next.IsZero() {
		q.sweeping = false
		return
	}
	time.AfterFunc(time.Until(next), q.sweep)
}

func (api *gameAPI) configureSeasonQueue(raw, mount string, railway bool) {
	if raw == "" {
		return
	}
	q, err := newResultQueue(raw, railway)
	if err != nil {
		log.Print("season queue inactive: invalid private Redis configuration")
		return
	}
	if mount != "" || railway {
		key, err := loadQueueSigningKey(mount)
		if err != nil {
			log.Print("season queue inactive: volume signing key unavailable")
			return
		}
		api.key = key
	}
	api.queue = q
}

func (api *gameAPI) queuePriority(roster []gameSlot, key catalog.TeamKey) int {
	input, ok := api.franchiseRatingInputs[key]
	talent, rated := draft.FranchiseTalent(api.index, key)
	franchise := 50.0 // neutral raw component fallback; no display rescaling
	if ok && rated {
		if raw, valid := draft.FranchiseOverall(input.ownership, talent, input.coaching); valid {
			franchise = raw
		}
	}
	return seasonPriority(roster, franchise)
}

func seasonPriority(roster []gameSlot, franchise float64) int {
	if len(roster) == 0 {
		return int(math.Round((50 + franchise) * 1000))
	}
	sum := 0.0
	for _, slot := range roster {
		if slot.Pick != nil && slot.Pick.Player.Rating != nil {
			if rating := *slot.Pick.Player.Rating; rating >= 0 && rating <= 100 {
				sum += rating
				continue
			}
		}
		sum += 50
	}
	return int(math.Round((sum/float64(len(roster)) + franchise) * 1000))
}
