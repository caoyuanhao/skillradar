// Package scheduler periodically picks due companies and syncs them with a
// bounded worker pool, a per-company Redis lock and adaptive intervals.
package scheduler

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"skillradar/ingestion/internal/lock"
	"skillradar/ingestion/internal/store"
	"skillradar/ingestion/internal/syncer"
)

type Scheduler struct {
	Store   *store.Store
	Syncer  *syncer.Syncer
	Locker  *lock.Locker
	Policy  Policy
	Workers int
	Tick    time.Duration
	LockTTL time.Duration
	Log     *slog.Logger

	mu       sync.Mutex
	inflight map[int64]bool
}

// Run blocks until ctx is cancelled, then waits for in-flight syncs.
func (s *Scheduler) Run(ctx context.Context) {
	s.inflight = map[int64]bool{}
	work := make(chan store.Company)
	var wg sync.WaitGroup
	for range s.Workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c := range work {
				s.syncOne(ctx, c)
			}
		}()
	}

	ticker := time.NewTicker(s.Tick)
	defer ticker.Stop()
	s.Log.Info("scheduler started", "workers", s.Workers, "tick", s.Tick.String())
	for {
		s.dispatch(ctx, work)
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

func (s *Scheduler) dispatch(ctx context.Context, work chan<- store.Company) {
	due, err := s.Store.DueCompanies(ctx, time.Now(), s.Workers*4)
	if err != nil {
		if ctx.Err() == nil {
			s.Log.Error("load due companies", "err", err)
		}
		return
	}
	for _, c := range due {
		if !s.claim(c.ID) {
			continue // still running from a previous tick
		}
		select {
		case work <- c:
		case <-ctx.Done():
			s.release(c.ID)
			return
		}
	}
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

func (s *Scheduler) syncOne(ctx context.Context, c store.Company) {
	defer s.release(c.ID)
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

func (s *Scheduler) syncAndSchedule(ctx context.Context, c store.Company, trigger string) (store.SyncStats, error) {
	started := time.Now()
	stats, err := s.Syncer.SyncCompany(ctx, c, trigger)
	bg := context.WithoutCancel(ctx) // bookkeeping must survive shutdown
	now := time.Now()
	if err != nil {
		if ctx.Err() != nil {
			return stats, err // shutting down: leave it due
		}
		next := s.Policy.NextAfterFailure(now, c.Tier, c.ConsecutiveFailures+1)
		s.Log.Warn("company sync failed", "company", c.Name, "err", err,
			"failures", c.ConsecutiveFailures+1, "next", next.Format(time.RFC3339))
		if recErr := s.Store.RecordFailure(bg, c.ID, trigger, started, now, err, next); recErr != nil {
			s.Log.Error("record failure", "company", c.Name, "err", recErr)
		}
		if ShouldDeactivate(err, c.ConsecutiveFailures+1) {
			s.Log.Warn("deactivating company: board keeps returning not found", "company", c.Name,
				"ats", c.ATS, "board", c.BoardToken, "failures", c.ConsecutiveFailures+1)
			if dErr := s.Store.Deactivate(bg, c.ID, "deactivated: board not found "+
				strconv.Itoa(c.ConsecutiveFailures+1)+" times in a row: "+err.Error()); dErr != nil {
				s.Log.Error("deactivate", "company", c.Name, "err", dErr)
			}
		}
		return stats, err
	}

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
