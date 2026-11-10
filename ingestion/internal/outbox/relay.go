// Package outbox relays rows from the transactional outbox to Kafka.
// Delivery is at-least-once: if the process dies after Kafka acknowledges
// but before the rows are marked published, they are sent again, so
// consumers must deduplicate on event_id.
package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"

	"skillradar/ingestion/internal/events"
	"skillradar/ingestion/internal/store"
)

// Source is the part of the store the relay needs (fakeable in tests).
type Source interface {
	PublishOutbox(ctx context.Context, limit int, publish func(context.Context, []store.OutboxRow) error) (int, error)
}

type Relay struct {
	Source   Source
	Client   *kgo.Client
	Topic    string
	Batch    int
	Interval time.Duration
	Log      *slog.Logger
}

// Run polls until ctx is cancelled. When a batch is full it loops
// immediately to drain backlogs quickly.
func (r *Relay) Run(ctx context.Context) {
	r.Log.Info("outbox relay started", "topic", r.Topic)
	failures := 0
	for {
		n, err := r.Source.PublishOutbox(ctx, r.Batch, r.publish)
		wait := r.Interval
		switch {
		case err != nil && ctx.Err() == nil:
			failures++
			wait = min(r.Interval<<min(failures, 6), time.Minute)
			r.Log.Warn("outbox publish failed", "err", err, "retry_in", wait.String())
		case n > 0:
			failures = 0
			r.Log.Debug("outbox published", "events", n)
			if n == r.Batch {
				wait = 0
			}
		default:
			failures = 0
		}
		select {
		case <-ctx.Done():
			r.Log.Info("outbox relay stopped")
			return
		case <-time.After(wait):
		}
	}
}

func (r *Relay) publish(ctx context.Context, rows []store.OutboxRow) error {
	records := make([]*kgo.Record, 0, len(rows))
	for _, row := range rows {
		value, err := json.Marshal(events.Envelope{
			EventID: row.EventID, Type: row.EventType, Version: 1,
			OccurredAt: row.OccurredAt.UTC(), Payload: row.Payload,
		})
		if err != nil {
			return err
		}
		records = append(records, &kgo.Record{
			Topic:   r.Topic,
			Key:     []byte(strconv.FormatInt(row.AggregateID, 10)),
			Value:   value,
			Headers: []kgo.RecordHeader{{Key: "event_type", Value: []byte(row.EventType)}},
		})
	}
	return r.Client.ProduceSync(ctx, records...).FirstErr()
}

// EnsureTopic creates the topic if it does not exist.
func EnsureTopic(ctx context.Context, client *kgo.Client, topic string, partitions int32) error {
	adm := kadm.NewClient(client)
	resp, err := adm.CreateTopics(ctx, partitions, -1, nil, topic)
	if err != nil {
		return err
	}
	for _, t := range resp {
		if t.Err != nil && !errors.Is(t.Err, kerr.TopicAlreadyExists) {
			return fmt.Errorf("create topic %s: %w", t.Topic, t.Err)
		}
	}
	return nil
}
