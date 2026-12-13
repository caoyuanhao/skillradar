// Package syncer fetches a company's board, normalizes it and hands the
// result to the store, which diffs and persists it transactionally.
package syncer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"skillradar/ingestion/internal/connector"
	"skillradar/ingestion/internal/diff"
	"skillradar/ingestion/internal/normalize"
	"skillradar/ingestion/internal/store"
)

// Store is the part of *store.Store the syncer uses.
type Store interface {
	ApplySync(ctx context.Context, c store.Company, trigger string, started time.Time, fetched []diff.Fetched,
		opts diff.Options) (store.SyncStats, error)
	JobRef(ctx context.Context, id int64) (store.Company, string, error)
	ApplyJobRefresh(ctx context.Context, jobID int64, fetched *diff.Fetched) (store.SyncStats, error)
}

type Syncer struct {
	Store      Store
	Connectors connector.Registry
	Options    diff.Options
	Log        *slog.Logger
}

// Normalize converts raw ATS jobs into diff input.
func Normalize(jobs []connector.Job) []diff.Fetched {
	out := make([]diff.Fetched, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, normalizeOne(j))
	}
	return out
}

func normalizeOne(j connector.Job) diff.Fetched {
	text := normalize.HTMLToText(j.DescriptionHTML)
	return diff.Fetched{Job: j, Text: text, Hash: normalize.ContentHash(j.Title, j.Location, text)}
}

// SyncCompany performs one full sync. Fetch errors are returned unrecorded;
// the caller decides on backoff and calls Store.RecordFailure.
func (s *Syncer) SyncCompany(ctx context.Context, c store.Company, trigger string) (store.SyncStats, error) {
	started := time.Now().UTC()
	conn, err := s.Connectors.Get(c.ATS)
	if err != nil {
		return store.SyncStats{}, err
	}
	jobs, err := conn.ListJobs(ctx, c.BoardToken)
	if err != nil {
		return store.SyncStats{}, fmt.Errorf("list %s/%s: %w", c.ATS, c.BoardToken, err)
	}
	stats, err := s.Store.ApplySync(ctx, c, trigger, started, Normalize(jobs), s.Options)
	if err != nil {
		return stats, fmt.Errorf("apply sync %s: %w", c.Name, err)
	}
	s.Log.Info("company synced", "company", c.Name, "ats", c.ATS, "trigger", trigger,
		"fetched", stats.Fetched, "created", stats.Created, "updated", stats.Updated,
		"reopened", stats.Reopened, "missed", stats.Missed, "closed", stats.Closed,
		"anomaly", stats.Anomaly, "took_ms", time.Since(started).Milliseconds())
	return stats, nil
}

// RefreshJob re-checks a single job (lazy refresh when a user opens it).
func (s *Syncer) RefreshJob(ctx context.Context, jobID int64) (store.SyncStats, error) {
	c, externalID, err := s.Store.JobRef(ctx, jobID)
	if err != nil {
		return store.SyncStats{}, err
	}
	conn, err := s.Connectors.Get(c.ATS)
	if err != nil {
		return store.SyncStats{}, err
	}
	j, err := conn.GetJob(ctx, c.BoardToken, externalID)
	switch {
	case errors.Is(err, connector.ErrNotFound):
		return s.Store.ApplyJobRefresh(ctx, jobID, nil)
	case err != nil:
		return store.SyncStats{}, fmt.Errorf("get %s/%s/%s: %w", c.ATS, c.BoardToken, externalID, err)
	}
	f := normalizeOne(*j)
	return s.Store.ApplyJobRefresh(ctx, jobID, &f)
}
