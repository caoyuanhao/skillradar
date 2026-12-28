// Package scheduler periodically picks due companies and syncs them with a
// bounded worker pool, a per-company Redis lock and adaptive intervals.
package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"skillradar/ingestion/internal/lock"
	"skillradar/ingestion/internal/store"
)

// Companies is the part of store.Store that scheduling needs.
type Companies interface {
	DueCompanies(ctx context.Context, now time.Time, limit int) ([]store.Company, error)
	ScheduleNext(ctx context.Context, id int64, next time.Time, tier string) error
	RecordFailure(ctx context.Context, id int64, trigger string, started, now time.Time, syncErr error, next time.Time) (store.NotFoundStreak, error)
	Deactivate(ctx context.Context, id int64, reason string) error
}

// Syncer is the part of syncer.Syncer that scheduling needs.
type Syncer interface {
	SyncCompany(ctx context.Context, c store.Company, trigger string) (store.SyncStats, error)
}

type Scheduler struct {
	Store   Companies
	Syncer  Syncer
	Locker  *lock.Locker
	Policy  Policy
	Workers int
	Tick    time.Duration
	LockTTL time.Duration
	Log     *slog.Logger
	// Breaker, when set, pauses dispatching while the network is down.
	Breaker *Breaker

	mu       sync.Mutex
	inflight map[int64]bool
}

// Run blocks until ctx is cancelled, then waits for in-flight syncs.
func (s *Scheduler) Run(ctx context.Context) {
	s.inflight = map[int64]bool{}
	work := make(chan job)
	var wg sync.WaitGroup
	for range s.Workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range work {
				s.syncOne(ctx, j)
			}
		}()
	}

	ticker := time.NewTicker(s.Tick)
	defer ticker.Stop()
	s.Log.Info("scheduler started", "workers", s.Workers, "tick", s.Tick.String())
	for {
		// After a break (the laptop was off) every company is due. Such a
		// backlog is worked off batch after batch without waiting for ticks;
		// the limit is then the request rate per host. Each company goes out
		// once per tick at most, or one that cannot be synced now (Redis is
		// down, say) would come straight back.
		start, sent := time.Now(), map[int64]bool{}
		for s.dispatch(ctx, work, sent) {
		}
		if len(sent) > s.batch() {
			s.Log.Info("backlog dispatched", "companies", len(sent), "took", time.Since(start).Round(time.Second).String())
		}
		select {
		case <-ctx.Done():
			close(work)
			wg.Wait()
			s.Log.Info("scheduler stopped")
			return
		case <-ticker.C:
		}
	}
}

// job is one company to sync; probe marks the single sync sent out to test
// whether the network is back while the breaker is open.
type job struct {
	c     store.Company
	probe bool
}

func (s *Scheduler) batch() int { return s.Workers * 4 }

// dispatch hands one batch of due companies to the workers, except those in
// sent, and adds them to it. more means that others may be due as well.
func (s *Scheduler) dispatch(ctx context.Context, work chan<- job, sent map[int64]bool) (more bool) {
	probe := false
	if s.Breaker != nil {
		var ok bool
		if ok, probe = s.Breaker.Permit(time.Now()); !ok {
			return false
		}
	}
	due, err := s.Store.DueCompanies(ctx, time.Now(), s.batch())
	if err != nil {
		if ctx.Err() == nil {
			s.Log.Error("load due companies", "err", err)
		}
		if probe {
			s.Breaker.Abandon()
		}
		return false
	}
	for _, c := range due {
		if sent[c.ID] || !s.claim(c.ID) {
			continue // just handed out, or still running from a previous tick
		}
		select {
		case work <- job{c: c, probe: probe}:
			if probe {
				return false // one probe at a time
			}
			sent[c.ID] = true
			more = len(due) == s.batch()
		case <-ctx.Done():
			s.release(c.ID)
			if probe {
				s.Breaker.Abandon()
			}
			return false
		}
	}
	if probe {
		s.Breaker.Abandon() // nothing was due
	}
	return more
}

func (s *Scheduler) claim(id int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inflight[id] {
		return false
	}
	s.inflight[id] = true
	return true
}

func (s *Scheduler) release(id int64) {
	s.mu.Lock()
	delete(s.inflight, id)
	s.mu.Unlock()
}

// SyncNow runs one company immediately (admin trigger), honouring the lock.
func (s *Scheduler) SyncNow(ctx context.Context, c store.Company) (store.SyncStats, bool, error) {
	lk, ok, err := s.Locker.TryLock(ctx, lockKey(c.ID), s.LockTTL)
	if err != nil || !ok {
		return store.SyncStats{}, false, err
	}
	defer func() { _, _ = lk.Unlock(context.WithoutCancel(ctx)) }()
	stats, err := s.syncAndSchedule(ctx, c, "manual")
	return stats, true, err
}

func (s *Scheduler) syncOne(ctx context.Context, j job) {
	c := j.c
	defer s.release(c.ID)
	if j.probe {
		// A probe that ends without reaching anything frees the slot. After
		// a verdict (Reached / Unreachable) this is a no-op.
		defer s.Breaker.Abandon()
	}
	lk, ok, err := s.Locker.TryLock(ctx, lockKey(c.ID), s.LockTTL)
	if err != nil {
		s.Log.Error("acquire lock", "company", c.Name, "err", err)
		return
	}
	if !ok {
		s.Log.Debug("company locked elsewhere, skipping", "company", c.Name)
		return
	}
	defer func() { _, _ = lk.Unlock(context.WithoutCancel(ctx)) }()
	_, _ = s.syncAndSchedule(ctx, c, "scheduled")
}

// networkDown feeds the breaker and reports whether this failure should be
// left unrecorded because the network, not the company, is at fault.
func (s *Scheduler) networkDown(c store.Company, err error) bool {
	if s.Breaker == nil {
		return false
	}
	now := time.Now()
	if !IsNetworkError(err) {
		s.reached(now)
		return false
	}
	open, opened := s.Breaker.Unreachable(now)
	if opened {
		s.Log.Warn("network looks down: pausing syncs", "failures_in_a_row", s.Breaker.Threshold,
			"last_company", c.Name, "err", err)
	}
	return open
}

func (s *Scheduler) reached(now time.Time) {
	if s.Breaker == nil {
		return
	}
	if down, held := s.Breaker.Reached(now); down > 0 {
		s.Log.Info("network is back: resuming syncs", "down_for", down.Round(time.Second).String(),
			"failures_not_recorded", held)
	}
}

func (s *Scheduler) syncAndSchedule(ctx context.Context, c store.Company, trigger string) (store.SyncStats, error) {
	started := time.Now()
	stats, err := s.Syncer.SyncCompany(ctx, c, trigger)
	bg := context.WithoutCancel(ctx) // bookkeeping must survive shutdown
	now := time.Now()
	if err != nil {
		if ctx.Err() != nil {
			return stats, err // shutting down: leave it due
		}
		if s.networkDown(c, err) {
			return stats, err // not the company's fault: leave it due
		}
		next := s.Policy.NextAfterFailure(now, c.Tier, c.ConsecutiveFailures+1)
		s.Log.Warn("company sync failed", "company", c.Name, "err", err,
			"failures", c.ConsecutiveFailures+1, "next", next.Format(time.RFC3339))
		streak, recErr := s.Store.RecordFailure(bg, c.ID, trigger, started, now, err, next)
		if recErr != nil {
			s.Log.Error("record failure", "company", c.Name, "err", recErr)
		}
		if ShouldDeactivate(err, streak, now) {
			since := streak.Since.UTC().Format(time.RFC3339)
			s.Log.Warn("deactivating company: board keeps returning not found", "company", c.Name,
				"ats", c.ATS, "board", c.BoardToken, "times", streak.Count, "since", since)
			if dErr := s.Store.Deactivate(bg, c.ID, fmt.Sprintf("board not found %d times since %s: %v",
				streak.Count, since, err)); dErr != nil {
				s.Log.Error("deactivate", "company", c.Name, "err", dErr)
			}
		}
		return stats, err
	}

	s.reached(now)
	var lastChange time.Time
	if c.LastChangeAt != nil {
		lastChange = *c.LastChangeAt
	}
	next, tier := s.Policy.NextAfterSuccess(now, c.Tier, stats.Changed(), lastChange, c.CreatedAt)
	if tier != c.Tier {
		s.Log.Info("company tier changed", "company", c.Name, "from", c.Tier, "to", tier)
	}
	if err := s.Store.ScheduleNext(bg, c.ID, next, tier); err != nil {
		s.Log.Error("schedule next", "company", c.Name, "err", err)
	}
	return stats, nil
}

func lockKey(id int64) string { return "lock:ingestion:sync:company:" + strconv.FormatInt(id, 10) }
