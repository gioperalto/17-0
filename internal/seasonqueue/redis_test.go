package seasonqueue

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

func TestPrivateRedisConfiguration(t *testing.T) {
	for _, tt := range []struct {
		url            string
		railway, valid bool
	}{
		{"redis://default:dummy@redis.railway.internal:6379", true, true},
		{"redis://127.0.0.1:6379", false, true}, {"rediss://[::1]:6379/0", false, true},
		{"redis://127.0.0.1:6379", true, false}, {"redis://redis.railway.internal.example", true, false},
		{"redis://public.example", false, false}, {"redis://localhost/1", false, false},
		{"redis://localhost:0", false, false}, {"redis://localhost?foo=bar", false, false},
	} {
		_, err := New(tt.url, "test", tt.railway)
		if (err == nil) != tt.valid {
			t.Errorf("unexpected validity: %v", err)
		}
	}
}

func realStore(t *testing.T) *Store {
	t.Helper()
	raw := os.Getenv("SEASON_QUEUE_TEST_REDIS_URL")
	if raw == "" {
		t.Skip("set SEASON_QUEUE_TEST_REDIS_URL for real Redis tests")
	}
	s, err := New(raw, fmt.Sprintf("test-%d", time.Now().UnixNano()), false)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRealRedisPriorityFIFOAndRetry(t *testing.T) {
	s := realStore(t)
	ctx := context.Background()
	for _, step := range []struct {
		id                    string
		priority, rank, total int
	}{{"first", 10, 1, 1}, {"high", 50, 1, 2}, {"high-tie", 50, 2, 3}, {"first", 100, 3, 3}} {
		r, n, err := s.Enqueue(ctx, step.id, step.priority)
		if err != nil || r != step.rank || n != step.total {
			t.Fatalf("%s: %d/%d %v", step.id, r, n, err)
		}
	}
	for i, want := range []string{"high", "high-tie", "first", ""} {
		got, err := s.Claim(ctx)
		if err != nil || got != want {
			t.Fatalf("claim %q vs %q: %v", got, want, err)
		}
		if got != "" {
			r, n, err := s.Rank(ctx, got)
			if err != nil || r != 0 || n != 2-i {
				t.Fatalf("claimed rank: %d/%d %v", r, n, err)
			}
		}
	}
}

func TestRealRedisAgeAndExpiry(t *testing.T) {
	t.Parallel()
	s := realStore(t)
	ctx := context.Background()
	if _, _, err := s.Enqueue(ctx, "old", 1); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2100 * time.Millisecond)
	if r, n, err := s.Enqueue(ctx, "new", 200000); r != 2 || n != 2 || err != nil {
		t.Fatalf("age override: %d/%d %v", r, n, err)
	}
	if id, err := s.Claim(ctx); id != "old" || err != nil {
		t.Fatalf("%s %v", id, err)
	}
	time.Sleep(15100 * time.Millisecond)
	if r, n, err := s.Rank(ctx, "new"); r != 0 || n != 0 || err != nil {
		t.Fatalf("expiry: %d/%d %v", r, n, err)
	}
	if id, err := s.Claim(ctx); id != "" || err != nil {
		t.Fatalf("expired claim: %s %v", id, err)
	}
}

func TestRealRedisContentionAndCapacity(t *testing.T) {
	s := realStore(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := range Capacity {
		wg.Go(func() {
			id := fmt.Sprintf("job-%d", i)
			r, n, err := s.Enqueue(ctx, id, i)
			if err != nil || r < 1 || r > n || n > Capacity {
				t.Errorf("enqueue %s: %d/%d %v", id, r, n, err)
			}
		})
	}
	wg.Wait()
	if _, _, err := s.Enqueue(ctx, "extra", 0); !errors.Is(err, ErrFull) {
		t.Fatalf("cap: %v", err)
	}
	claimed := make(chan string, Capacity)
	for range Capacity {
		wg.Go(func() {
			id, err := s.Claim(ctx)
			if err != nil || id == "" {
				t.Errorf("claim: %v", err)
				return
			}
			claimed <- id
			r, n, e := s.Rank(ctx, id)
			if e != nil || r != 0 || n >= Capacity {
				t.Errorf("rank after claim: %d/%d %v", r, n, e)
			}
		})
	}
	wg.Wait()
	close(claimed)
	seen := map[string]bool{}
	for id := range claimed {
		if seen[id] {
			t.Errorf("duplicate claim %s", id)
		}
		seen[id] = true
	}
	if len(seen) != Capacity {
		t.Fatalf("only %d claims", len(seen))
	}
}
