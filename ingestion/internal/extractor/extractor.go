// Package extractor runs skill extraction as a service: a backfill over all
// versions that are missing or stale (taxonomy changed), and a Kafka
// consumer that extracts new versions as jobs.changed events arrive.
package extractor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	consumeLoop(ctx, client, s.handleBatch, 5*time.Second, s.Log)
	s.Log.Info("event consumer stopped")
}

// handleBatch extracts and saves the versions a batch of events announces.
func (s *Service) handleBatch(ctx context.Context, records []*kgo.Record) error {
	var xs []store.Extraction
	for _, r := range records {
		v, ok, err := s.versionFor(ctx, r)
		if err != nil {
			return fmt.Errorf("event at offset %d: %w", r.Offset, err)
		}
		if !ok {
			continue
		}
		x, err := s.extractOne(ctx, v)
		if err != nil {
			return fmt.Errorf("extract job %d: %w", v.JobID, err)
		}
		xs = append(xs, x)
	}
	if err := s.Store.SaveExtractions(ctx, xs); err != nil {
		return fmt.Errorf("save: %w", err)
	}
	if len(xs) > 0 {
		s.Log.Info("extracted from events", "versions", len(xs))
	}
	return nil
}

// consumeLoop polls, hands each batch to handle and commits it once handled.
//
// A failed batch is not committed, and that alone would not bring it back:
// the client's fetch position is already past it, so the next good batch
// would commit over it. The partitions are rewound to the batch's first
// offsets instead, and the batch is fetched again after retryAfter. After
// maxBatchAttempts failures in a row the batch is committed anyway, so one
// event that can never be handled does not stall its partition; the
// periodic backfill extracts whatever it announced.
func consumeLoop(ctx context.Context, client *kgo.Client, handle func(context.Context, []*kgo.Record) error,
	retryAfter time.Duration, log *slog.Logger) {
	failures := 0
	for {
		fetches := client.PollFetches(ctx)
		if ctx.Err() != nil {
			return
		}
		fetches.EachError(func(topic string, p int32, err error) {
			log.Warn("fetch error", "topic", topic, "partition", p, "err", err)
		})
		records := fetches.Records()
		if len(records) == 0 {
			continue
		}
		if err := handle(ctx, records); err != nil {
			if ctx.Err() != nil {
				return
			}
			failures++
			if failures >= maxBatchAttempts {
				log.Error("event batch keeps failing; skipping it, the backfill will catch up",
					"records", len(records), "attempts", failures, "err", err)
				failures = 0
				if err := client.CommitRecords(ctx, records...); err != nil && ctx.Err() == nil {
					log.Warn("commit offsets", "err", err)
				}
				continue
			}
			log.Warn("event batch failed; will retry it", "records", len(records), "attempt", failures, "err", err)
			client.SetOffsets(rewindTo(records))
			select {
			case <-ctx.Done():
				return
			case <-time.After(retryAfter):
			}
			continue
		}
		failures = 0
		if err := client.CommitRecords(ctx, records...); err != nil && ctx.Err() == nil {
			log.Warn("commit offsets", "err", err)
		}
	}
}

const maxBatchAttempts = 5

// rewindTo returns, per partition, the first offset of the batch.
func rewindTo(records []*kgo.Record) map[string]map[int32]kgo.EpochOffset {
	out := map[string]map[int32]kgo.EpochOffset{}
	for _, r := range records {
		ps := out[r.Topic]
		if ps == nil {
			ps = map[int32]kgo.EpochOffset{}
			out[r.Topic] = ps
		}
		if cur, ok := ps[r.Partition]; !ok || r.Offset < cur.Offset {
			ps[r.Partition] = kgo.EpochOffset{Epoch: r.LeaderEpoch, Offset: r.Offset}
		}
	}
	return out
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
