package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"skillradar/ingestion/internal/lock"
	"skillradar/ingestion/internal/store"
)

// fakeStore is a company table in memory.
type fakeStore struct {
	mu       sync.Mutex
	next     map[int64]time.Time // next_sync_at by company
	queries  int                 // calls of DueCompanies
	failures int                 // failures recorded
}

func (f *fakeStore) DueCompanies(ctx context.Context, now time.Time, limit int) ([]store.Company, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries++
	var due []store.Company
	for id, next := range f.next {
		if !next.After(now) {
			due = append(due, store.Company{ID: id, Name: fmt.Sprint(id), Tier: "normal", NextSyncAt: next, CreatedAt: now})
		}
	}
	slices.SortFunc(due, func(a, b store.Company) int { return a.NextSyncAt.Compare(b.NextSyncAt) })
	return due[:min(limit, len(due))], ctx.Err()
}

func (f *fakeStore) ScheduleNext(_ context.Context, id int64, next time.Time, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next[id] = next
	return nil
}

func (f *fakeStore) RecordFailure(ctx context.Context, id int64, _ string, _, _ time.Time, _ error, next time.Time) (store.NotFoundStreak, error) {
	f.mu.Lock()
	f.failures++
	f.mu.Unlock()
	return store.NotFoundStreak{}, f.ScheduleNext(ctx, id, next, "")
}

func (f *fakeStore) Deactivate(context.Context, int64, string) error { return nil }

func (f *fakeStore) counts() (queries, failures int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.queries, f.failures
}

// fakeSyncer counts the syncs of each company.
type fakeSyncer struct {
	mu   sync.Mutex
	runs map[int64]int
	sync func(ctx context.Context) error // optional
}

func (f *fakeSyncer) SyncCompany(ctx context.Context, c store.Company, _ string) (store.SyncStats, error) {
	f.mu.Lock()
	f.runs[c.ID]++
	f.mu.Unlock()
	if f.sync != nil {
		return store.SyncStats{}, f.sync(ctx)
	}
	return store.SyncStats{}, nil
}

// synced is the number of companies synced; twice reports if any was synced more than once.
func (f *fakeSyncer) synced() (n int, twice bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, runs := range f.runs {
		n++
		twice = twice || runs > 1
	}
	return n, twice
}

type harness struct {
	store  *fakeStore
	syncer *fakeSyncer
	redis  *miniredis.Miniredis
	sched  *Scheduler
	stop   func() // cancels Run and waits for it
}

// start runs a scheduler with 4 workers over n companies that are all due.
func start(t *testing.T, n int, tick time.Duration, prepare func(*harness)) *harness {
	t.Helper()
	h := &harness{store: &fakeStore{next: map[int64]time.Time{}}, syncer: &fakeSyncer{runs: map[int64]int{}}, redis: miniredis.RunT(t)}
	for id := range int64(n) {
		h.store.next[id] = time.Now().Add(time.Duration(id)*time.Second - time.Hour)
	}
	rdb := redis.NewClient(&redis.Options{Addr: h.redis.Addr(), MaxRetries: -1})
	h.sched = &Scheduler{Store: h.store, Syncer: h.syncer, Locker: lock.New(rdb), Policy: DefaultPolicy(),
		Workers: 4, Tick: tick, LockTTL: time.Minute, Log: slog.New(slog.DiscardHandler), Breaker: DefaultBreaker()}
	if prepare != nil {
		prepare(h)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.sched.Run(ctx); close(done) }()
	h.stop = func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("Run did not return")
		}
	}
	t.Cleanup(func() { h.stop(); _ = rdb.Close() })
	return h
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// In these tests the next tick is an hour away unless they say otherwise.

func TestBacklogDoesNotWaitForTicks(t *testing.T) {
	h := start(t, 100, time.Hour, nil)
	waitFor(t, "all companies", func() bool { n, _ := h.syncer.synced(); return n == 100 })
	h.stop()
	if _, twice := h.syncer.synced(); twice {
		t.Error("a company was synced twice")
	}
	// 100 due in batches of 16, some of which are still running at the next query.
	if q, _ := h.store.counts(); q < 7 || q > 12 {
		t.Errorf("%d queries", q)
	}
}

func TestWithoutBacklogOneBatchPerTick(t *testing.T) {
	h := start(t, 15, time.Hour, nil)
	waitFor(t, "all companies", func() bool { n, _ := h.syncer.synced(); return n == 15 })
	time.Sleep(50 * time.Millisecond)
	if q, _ := h.store.counts(); q != 1 {
		t.Errorf("%d queries, want 1", q)
	}
}

// While Redis is down no company can be locked, so all of them stay due.
func TestNothingComesBackBeforeTheNextTick(t *testing.T) {
	down := func(h *harness) { h.redis.SetError("LOADING Redis is loading the dataset in memory") }
	h := start(t, 100, time.Hour, down)
	waitFor(t, "the second query", func() bool { q, _ := h.store.counts(); return q >= 2 })
	time.Sleep(100 * time.Millisecond)
	if q, _ := h.store.counts(); q != 2 {
		t.Errorf("%d queries before the next tick, want 2", q)
	}

	h = start(t, 100, 20*time.Millisecond, down)
	time.Sleep(50 * time.Millisecond)
	if n, _ := h.syncer.synced(); n != 0 {
		t.Fatalf("%d synced without a lock", n)
	}
	h.redis.SetError("")
	waitFor(t, "all companies once Redis is back", func() bool { n, _ := h.syncer.synced(); return n == 100 })
}

// A sync can take longer than a tick.
func TestRunningCompanyIsNotSentAgain(t *testing.T) {
	h := start(t, 1, 5*time.Millisecond, func(h *harness) {
		h.syncer.sync = func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	})
	waitFor(t, "the sync", func() bool { n, _ := h.syncer.synced(); return n == 1 })
	commands := h.redis.CommandCount()
	queries, _ := h.store.counts()
	waitFor(t, "more ticks", func() bool { q, _ := h.store.counts(); return q >= queries+5 })
	if n := h.redis.CommandCount() - commands; n != 0 {
		t.Errorf("tried to lock it %d more times", n)
	}
}

func TestCompanyLockedElsewhereHoldsUpNoOther(t *testing.T) {
	h := start(t, 100, time.Hour, func(h *harness) { _ = h.redis.Set(lockKey(0), "another replica") })
	waitFor(t, "the other companies", func() bool { n, _ := h.syncer.synced(); return n == 99 })
	h.stop()
	if h.syncer.runs[0] != 0 {
		t.Error("synced a company that was locked elsewhere")
	}
}

func TestOutageStopsTheBacklog(t *testing.T) {
	h := start(t, 100, time.Hour, func(h *harness) {
		h.syncer.sync = func(context.Context) error { return &net.DNSError{Err: "no such host", Name: "api.lever.co"} }
	})
	waitFor(t, "the breaker", func() bool { _, down := h.sched.Breaker.Down(); return down })
	time.Sleep(100 * time.Millisecond) // for anything that might still go out
	h.stop()
	if n, _ := h.syncer.synced(); n > h.sched.batch() {
		t.Errorf("%d companies went out, want at most the batch in which it opened", n)
	}
	if _, f := h.store.counts(); f != h.sched.Breaker.Threshold-1 {
		t.Errorf("%d failures booked, want those before it opened", f)
	}
}

func TestShutdownDuringBacklog(t *testing.T) {
	h := start(t, 100, time.Hour, func(h *harness) {
		h.syncer.sync = func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	})
	waitFor(t, "busy workers", func() bool { n, _ := h.syncer.synced(); return n == 4 })
	h.stop() // fails the test if Run does not return
	if n, _ := h.syncer.synced(); n != 4 {
		t.Errorf("%d started, want no more after the shutdown", n)
	}
	if _, f := h.store.counts(); f != 0 {
		t.Errorf("%d failures booked for syncs cut short", f)
	}
}
