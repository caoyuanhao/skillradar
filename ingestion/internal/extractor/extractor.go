// Package extractor runs skill extraction as a service: a backfill over all
// versions that are missing or stale (taxonomy changed), and a Kafka
// consumer that extracts new versions as jobs.changed events arrive.
package extractor

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"runtime"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"skillradar/ingestion/internal/classify"
	"skillradar/ingestion/internal/events"
	"skillradar/ingestion/internal/skills"
	"skillradar/ingestion/internal/store"
)

type Service struct {
	Store     *store.Store
	Extractor *skills.Extractor
	Workers   int
	BatchSize int
	Log       *slog.Logger

	BoilerplateTTL time.Duration

	mu    sync.Mutex
	cache map[int64]bpEntry
}

type bpEntry struct {
	bp    skills.Boilerplate
	built time.Time
}

func (s *Service) taxonomyVersion() string { return s.Extractor.Taxonomy().Version }

// boilerplate returns the company's boilerplate set, rebuilding it when the
// cached copy is older than BoilerplateTTL.
func (s *Service) boilerplate(ctx context.Context, companyID int64) (skills.Boilerplate, error) {
	s.mu.Lock()
	if s.cache == nil {
		s.cache = map[int64]bpEntry{}
	}
	e, ok := s.cache[companyID]
	s.mu.Unlock()
	if ok && time.Since(e.built) < s.BoilerplateTTL {
		return e.bp, nil
	}
	texts, err := s.Store.CompanyCurrentTexts(ctx, companyID)
	if err != nil {
		return nil, err
	}
	bp := skills.BuildBoilerplate(texts)
	s.mu.Lock()
	s.cache[companyID] = bpEntry{bp: bp, built: time.Now()}
	s.mu.Unlock()
	return bp, nil
}

func (s *Service) extractOne(ctx context.Context, v store.VersionText) (store.Extraction, error) {
	bp, err := s.boilerplate(ctx, v.CompanyID)
	if err != nil {
		return store.Extraction{}, err
	}
	return store.Extraction{
		Version:         v,
		Class:           classify.Title(v.Title, v.Department),
		Result:          s.Extractor.ExtractWith(v.Text, bp),
		TaxonomyVersion: s.taxonomyVersion(),
	}, nil
}

// Backfill extracts every missing or stale version. It returns the number
// of versions processed.
func (s *Service) Backfill(ctx context.Context) (int, error) {
	workers := s.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	batch := max(s.BatchSize, 1)
	total, err := s.Store.CountStale(ctx, s.taxonomyVersion())
	if err != nil {
		return 0, err
	}
	if total == 0 {
		return 0, nil
	}
	s.Log.Info("backfill started", "stale_versions", total, "taxonomy", s.taxonomyVersion(), "workers", workers)
	start := time.Now()
	done := 0
	var after int64
	for {
		page, err := s.Store.StaleVersions(ctx, s.taxonomyVersion(), after, batch)
		if err != nil {
			return done, err
		}
		if len(page) == 0 {
			break
		}
		after = page[len(page)-1].VersionID

		out := make([]store.Extraction, len(page))
		errs := make([]error, len(page))
		var wg sync.WaitGroup
		next := make(chan int)
		for range workers {
			wg.Go(func() {
				for i := range next {
					out[i], errs[i] = s.extractOne(ctx, page[i])
				}
			})
		}
		for i := range page {
			next <- i
		}
		close(next)
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			return done, err
		}
		if err := s.Store.SaveExtractions(ctx, out); err != nil {
			return done, err
		}
		done += len(page)
		s.Log.Info("backfill progress", "done", done, "of", total,
			"rate_per_s", int(float64(done)/time.Since(start).Seconds()))
	}
	s.Log.Info("backfill finished", "versions", done, "took", time.Since(start).Round(time.Second).String())
	return done, nil
}

// Consume extracts versions announced on the jobs.changed topic. Offsets
// are committed only after the batch is saved (at-least-once; saving is
// idempotent, so redelivery is harmless).
func (s *Service) Consume(ctx context.Context, client *kgo.Client) {
	s.Log.Info("event consumer started")
	for {
		fetches := client.PollFetches(ctx)
		if ctx.Err() != nil {
			s.Log.Info("event consumer stopped")
			return
		}
		fetches.EachError(func(topic string, p int32, err error) {
			s.Log.Warn("fetch error", "topic", topic, "partition", p, "err", err)
		})
		var xs []store.Extraction
		var records []*kgo.Record
		failed := false
		fetches.EachRecord(func(r *kgo.Record) {
			records = append(records, r)
			if failed {
				return
			}
			v, ok, err := s.versionFor(ctx, r)
			if err != nil {
				failed = true
				s.Log.Warn("event handling failed", "err", err)
				return
			}
			if !ok {
				return
			}
			x, err := s.extractOne(ctx, v)
			if err != nil {
				failed = true
				s.Log.Warn("extraction failed", "job_id", v.JobID, "err", err)
				return
			}
			xs = append(xs, x)
		})
		if failed {
			// Do not commit; the periodic backfill catches anything missed.
			time.Sleep(5 * time.Second)
			continue
		}
		if err := s.Store.SaveExtractions(ctx, xs); err != nil {
			s.Log.Warn("save failed", "err", err)
			time.Sleep(5 * time.Second)
			continue
		}
		if len(xs) > 0 {
			s.Log.Info("extracted from events", "versions", len(xs))
		}
		if err := client.CommitRecords(ctx, records...); err != nil && ctx.Err() == nil {
			s.Log.Warn("commit offsets", "err", err)
		}
	}
}

// versionFor decides whether an event announces new content to extract.
func (s *Service) versionFor(ctx context.Context, r *kgo.Record) (store.VersionText, bool, error) {
	var env events.Envelope
	if err := json.Unmarshal(r.Value, &env); err != nil {
		s.Log.Warn("skipping malformed event", "offset", r.Offset, "err", err)
		return store.VersionText{}, false, nil
	}
	var p events.JobPayload
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		s.Log.Warn("skipping malformed payload", "event_id", env.EventID, "err", err)
		return store.VersionText{}, false, nil
	}
	switch env.Type {
	case events.JobCreated, events.JobUpdated:
	case events.JobReopened:
		if !p.ContentChanged {
			return store.VersionText{}, false, nil // same version, already extracted
		}
	default:
		return store.VersionText{}, false, nil // job.closed: nothing new to read
	}
	v, err := s.Store.VersionByNumber(ctx, p.JobID, p.Version)
	if errors.Is(err, store.ErrNotFound) {
		s.Log.Warn("event refers to unknown version", "job_id", p.JobID, "version", p.Version)
		return v, false, nil
	}
	return v, err == nil, err
}

// RunPeriodicBackfill re-runs Backfill every interval as a safety net.
func (s *Service) RunPeriodicBackfill(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n, err := s.Backfill(ctx); err != nil && ctx.Err() == nil {
				s.Log.Warn("periodic backfill failed", "err", err)
			} else if n > 0 {
				s.Log.Info("periodic backfill caught up", "versions", n)
			}
		}
	}
}
