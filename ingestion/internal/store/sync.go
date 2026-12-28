package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"skillradar/ingestion/internal/diff"
	"skillradar/ingestion/internal/events"
)

// SyncStats summarizes one applied plan.
type SyncStats struct {
	Fetched  int    `json:"fetched"`
	Created  int    `json:"created"`
	Updated  int    `json:"updated"`
	Seen     int    `json:"seen"`
	Reopened int    `json:"reopened"`
	Missed   int    `json:"missed"`
	Closed   int    `json:"closed"`
	Anomaly  string `json:"anomaly,omitempty"`
}

func (s SyncStats) Changed() bool { return s.Created+s.Updated+s.Reopened+s.Closed > 0 }

// ApplySync diffs a full listing against the stored jobs of the company and
// applies the result — job rows, versions, outbox events, company
// bookkeeping and the sync_runs record — in a single transaction.
func (s *Store) ApplySync(ctx context.Context, c Company, trigger string, started time.Time,
	fetched []diff.Fetched, opt diff.Options) (SyncStats, error) {

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SyncStats{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	// Row lock: serializes concurrent syncs / refreshes of one company even if
	// the Redis lock were lost (defense in depth).
	if _, err := tx.Exec(ctx, `SELECT 1 FROM ingestion.companies WHERE id = $1 FOR UPDATE`, c.ID); err != nil {
		return SyncStats{}, err
	}
	existing, err := loadExisting(ctx, tx, `company_id = $1`, c.ID)
	if err != nil {
		return SyncStats{}, err
	}

	now := time.Now().UTC()
	if opt.Now.IsZero() {
		opt.Now = now
	}
	plan := diff.Compute(existing, fetched, opt)
	stats, err := applyPlan(ctx, tx, c, plan, now)
	if err != nil {
		return stats, err
	}
	stats.Fetched = len(fetched)

	status := "ok"
	if plan.Anomaly != "" {
		status = "anomaly"
	}
	if _, err := tx.Exec(ctx, `UPDATE ingestion.companies SET last_synced_at = $2, last_success_at = $2,
		consecutive_failures = 0, last_error = NULL, not_found_count = 0, not_found_since = NULL,
		last_change_at = CASE WHEN $3 THEN $2 ELSE last_change_at END WHERE id = $1`,
		c.ID, now, stats.Changed()); err != nil {
		return stats, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO ingestion.sync_runs (company_id, trigger, status, started_at,
		finished_at, fetched, created, updated, reopened, missed, closed, detail)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NULLIF($12, ''))`,
		c.ID, trigger, status, started, now, stats.Fetched, stats.Created, stats.Updated,
		stats.Reopened, stats.Missed, stats.Closed, plan.Anomaly); err != nil {
		return stats, err
	}
	return stats, tx.Commit(ctx)
}

// ApplyJobRefresh applies a single-job check (lazy refresh). fetched == nil
// means the ATS reported the job as gone; a direct 404 is authoritative, so
// the job closes immediately (CloseAfter = 1).
func (s *Store) ApplyJobRefresh(ctx context.Context, jobID int64, fetched *diff.Fetched) (SyncStats, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SyncStats{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	var c Company
	err = tx.QueryRow(ctx, `SELECT c.id, c.name, c.ats, c.board_token FROM ingestion.companies c
		JOIN ingestion.jobs j ON j.company_id = c.id WHERE j.id = $1 FOR UPDATE OF c`, jobID).
		Scan(&c.ID, &c.Name, &c.ATS, &c.BoardToken)
	if errors.Is(err, pgx.ErrNoRows) {
		return SyncStats{}, ErrNotFound
	}
	if err != nil {
		return SyncStats{}, err
	}
	existing, err := loadExisting(ctx, tx, `id = $1`, jobID)
	if err != nil {
		return SyncStats{}, err
	}
	var list []diff.Fetched
	if fetched != nil {
		f := *fetched
		f.ExternalID = existing[0].ExternalID // a single fetch always refers to this job
		list = append(list, f)
	}
	now := time.Now().UTC()
	plan := diff.Compute(existing, list, diff.Options{CloseAfter: 1})
	stats, err := applyPlan(ctx, tx, c, plan, now)
	if err != nil {
		return stats, err
	}
	stats.Fetched = len(list)
	return stats, tx.Commit(ctx)
}

func loadExisting(ctx context.Context, tx pgx.Tx, where string, arg any) ([]diff.Existing, error) {
	rows, err := tx.Query(ctx, `SELECT id, external_id, status, content_hash, miss_count, current_version,
		last_seen_at FROM ingestion.jobs WHERE `+where, arg)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (diff.Existing, error) {
		var e diff.Existing
		err := r.Scan(&e.JobID, &e.ExternalID, &e.Status, &e.ContentHash, &e.MissCount, &e.Version, &e.LastSeenAt)
		return e, err
	})
}

type outboxEvent struct {
	eventType string
	payload   events.JobPayload
}

func payloadFor(c Company, jobID int64, f diff.Fetched, status string, version int, changed bool) events.JobPayload {
	return events.JobPayload{
		JobID: jobID, CompanyID: c.ID, Company: c.Name, ATS: c.ATS, ExternalID: f.ExternalID,
		Title: f.Title, Location: f.Location, URL: f.URL, Status: status, Version: version,
		ContentHash: f.Hash, ContentChanged: changed,
	}
}

const insertVersionSQL = `INSERT INTO ingestion.job_versions
	(job_id, version_no, content_hash, title, location, description_text, description_html, captured_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

func queueVersion(b *pgx.Batch, jobID int64, version int, f diff.Fetched, now time.Time) {
	b.Queue(insertVersionSQL, jobID, version, f.Hash, f.Title, f.Location, f.Text, f.DescriptionHTML, now)
}

// applyPlan executes the plan inside tx. Statements are pipelined with
// pgx.Batch; creates go first because their generated IDs feed the events.
func applyPlan(ctx context.Context, tx pgx.Tx, c Company, p diff.Plan, now time.Time) (SyncStats, error) {
	stats := SyncStats{
		Created: len(p.Create), Updated: len(p.Update), Seen: len(p.Seen),
		Reopened: len(p.Reopen), Missed: len(p.Miss), Closed: len(p.Close), Anomaly: p.Anomaly,
	}
	var evts []outboxEvent

	// 1. creates (need RETURNING id)
	if len(p.Create) > 0 {
		b := &pgx.Batch{}
		for _, f := range p.Create {
			b.Queue(`INSERT INTO ingestion.jobs (company_id, external_id, title, location, department, url,
				status, content_hash, current_version, source_published_at, source_updated_at,
				first_seen_at, last_seen_at, last_checked_at)
				VALUES ($1, $2, $3, $4, $5, $6, 'OPEN', $7, 1, $8, $9, $10, $10, $10) RETURNING id`,
				c.ID, f.ExternalID, f.Title, f.Location, f.Department, f.URL, f.Hash,
				f.PublishedAt, f.UpdatedAt, now)
		}
		ids := make([]int64, len(p.Create))
		br := tx.SendBatch(ctx, b)
		for i := range p.Create {
			if err := br.QueryRow().Scan(&ids[i]); err != nil {
				br.Close()
				return stats, fmt.Errorf("insert job %s: %w", p.Create[i].ExternalID, err)
			}
		}
		if err := br.Close(); err != nil {
			return stats, err
		}
		b = &pgx.Batch{}
		for i, f := range p.Create {
			queueVersion(b, ids[i], 1, f, now)
			evts = append(evts, outboxEvent{events.JobCreated, payloadFor(c, ids[i], f, diff.StatusOpen, 1, true)})
		}
		if err := tx.SendBatch(ctx, b).Close(); err != nil {
			return stats, fmt.Errorf("insert versions: %w", err)
		}
	}

	// 2. everything else
	b := &pgx.Batch{}
	for _, ch := range p.Update {
		v := ch.Existing.Version + 1
		queueVersion(b, ch.Existing.JobID, v, ch.Fetched, now)
		queueContentUpdate(b, ch, v, diff.StatusOpen, now)
		evts = append(evts, outboxEvent{events.JobUpdated, payloadFor(c, ch.Existing.JobID, ch.Fetched, diff.StatusOpen, v, true)})
	}
	for _, ch := range p.Reopen {
		v := ch.Existing.Version
		if ch.ContentChanged {
			v++
			queueVersion(b, ch.Existing.JobID, v, ch.Fetched, now)
		}
		queueContentUpdate(b, ch, v, diff.StatusOpen, now)
		evts = append(evts, outboxEvent{events.JobReopened, payloadFor(c, ch.Existing.JobID, ch.Fetched, diff.StatusOpen, v, ch.ContentChanged)})
	}
	for _, ch := range p.Seen {
		f := ch.Fetched
		b.Queue(`UPDATE ingestion.jobs SET department = $2, url = $3, source_updated_at = $4,
			miss_count = 0, last_seen_at = $5, last_checked_at = $5 WHERE id = $1`,
			ch.Existing.JobID, f.Department, f.URL, f.UpdatedAt, now)
	}
	for _, e := range p.Miss {
		b.Queue(`UPDATE ingestion.jobs SET miss_count = miss_count + 1, last_checked_at = $2 WHERE id = $1`, e.JobID, now)
	}
	for _, e := range p.Close {
		var payload events.JobPayload
		// closed_at is when the job was last listed, not when its absence was
		// confirmed (CloseAfter syncs later, days on a cold board): trends
		// would otherwise count it as open for those days.
		if err := tx.QueryRow(ctx, `UPDATE ingestion.jobs SET status = 'CLOSED', closed_at = last_seen_at,
			miss_count = miss_count + 1, last_checked_at = $2 WHERE id = $1
			RETURNING external_id, title, location, url, current_version, content_hash`, e.JobID, now).
			Scan(&payload.ExternalID, &payload.Title, &payload.Location, &payload.URL, &payload.Version, &payload.ContentHash); err != nil {
			return stats, fmt.Errorf("close job %d: %w", e.JobID, err)
		}
		payload.JobID, payload.CompanyID, payload.Company, payload.ATS, payload.Status = e.JobID, c.ID, c.Name, c.ATS, diff.StatusClosed
		evts = append(evts, outboxEvent{events.JobClosed, payload})
	}

	for _, ev := range evts {
		data, err := json.Marshal(ev.payload)
		if err != nil {
			return stats, err
		}
		b.Queue(`INSERT INTO ingestion.outbox (event_id, aggregate_type, aggregate_id, event_type, payload, occurred_at)
			VALUES ($1, 'job', $2, $3, $4, $5)`, uuid.New(), ev.payload.JobID, ev.eventType, data, now)
	}
	if b.Len() > 0 {
		if err := tx.SendBatch(ctx, b).Close(); err != nil {
			return stats, fmt.Errorf("apply plan: %w", err)
		}
	}
	return stats, nil
}

func queueContentUpdate(b *pgx.Batch, ch diff.Change, version int, status string, now time.Time) {
	f := ch.Fetched
	b.Queue(`UPDATE ingestion.jobs SET title = $2, location = $3, department = $4, url = $5,
		content_hash = $6, current_version = $7, status = $8, closed_at = NULL, miss_count = 0,
		source_updated_at = $9, last_seen_at = $10, last_checked_at = $10 WHERE id = $1`,
		ch.Existing.JobID, f.Title, f.Location, f.Department, f.URL, f.Hash, version, status, f.UpdatedAt, now)
}
