package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type OutboxRow struct {
	ID          int64
	EventID     string
	AggregateID int64
	EventType   string
	Payload     []byte
	OccurredAt  time.Time
}

// PruneOutbox deletes rows published before cutoff, batch rows at a time
// (short transactions, no long locks). Unpublished rows are never touched.
// Kafka keeps events for 7 days, so the outbox needs no longer history.
func (s *Store) PruneOutbox(ctx context.Context, cutoff time.Time, batch int) (int64, error) {
	var total int64
	for {
		tag, err := s.pool.Exec(ctx, `DELETE FROM ingestion.outbox WHERE id IN (
			SELECT id FROM ingestion.outbox WHERE published_at IS NOT NULL AND published_at < $1
			ORDER BY id LIMIT $2)`, cutoff, batch)
		if err != nil {
			return total, err
		}
		total += tag.RowsAffected()
		if tag.RowsAffected() < int64(batch) || ctx.Err() != nil {
			return total, ctx.Err()
		}
	}
}

// PublishOutbox claims up to limit unpublished rows (FOR UPDATE SKIP LOCKED,
// so several relay replicas never send the same row concurrently), hands them
// to publish, and marks them published only if publish succeeds. On failure
// the claim is released and attempts/last_error are recorded.
func (s *Store) PublishOutbox(ctx context.Context, limit int, publish func(context.Context, []OutboxRow) error) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	rows, err := tx.Query(ctx, `SELECT id, event_id::text, aggregate_id, event_type, payload, occurred_at
		FROM ingestion.outbox WHERE published_at IS NULL ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return 0, err
	}
	batch, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (OutboxRow, error) {
		var o OutboxRow
		err := r.Scan(&o.ID, &o.EventID, &o.AggregateID, &o.EventType, &o.Payload, &o.OccurredAt)
		return o, err
	})
	if err != nil || len(batch) == 0 {
		return 0, err
	}

	ids := make([]int64, len(batch))
	for i, o := range batch {
		ids[i] = o.ID
	}
	if pubErr := publish(ctx, batch); pubErr != nil {
		_ = tx.Rollback(ctx)
		msg := pubErr.Error()
		if len(msg) > 500 {
			msg = msg[:500]
		}
		_, _ = s.pool.Exec(ctx, `UPDATE ingestion.outbox SET attempts = attempts + 1, last_error = $2
			WHERE id = ANY($1)`, ids, msg)
		return 0, pubErr
	}
	if _, err := tx.Exec(ctx, `UPDATE ingestion.outbox SET published_at = now(), attempts = attempts + 1,
		last_error = NULL WHERE id = ANY($1)`, ids); err != nil {
		return 0, err
	}
	return len(batch), tx.Commit(ctx)
}
