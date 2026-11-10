package outbox

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kfake"
	"github.com/twmb/franz-go/pkg/kgo"

	"skillradar/ingestion/internal/events"
	"skillradar/ingestion/internal/store"
)

// fakeSource serves rows once and records what was acknowledged.
type fakeSource struct {
	mu      sync.Mutex
	pending []store.OutboxRow
	acked   int
}

func (f *fakeSource) PublishOutbox(ctx context.Context, limit int, publish func(context.Context, []store.OutboxRow) error) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := min(limit, len(f.pending))
	if n == 0 {
		return 0, nil
	}
	if err := publish(ctx, f.pending[:n]); err != nil {
		return 0, err
	}
	f.pending = f.pending[n:]
	f.acked += n
	return n, nil
}

func TestRelayPublishesEnvelopes(t *testing.T) {
	cluster, err := kfake.NewCluster(kfake.NumBrokers(1))
	if err != nil {
		t.Fatal(err)
	}
	defer cluster.Close()
	brokers := cluster.ListenAddrs()

	producer, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		t.Fatal(err)
	}
	defer producer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := EnsureTopic(ctx, producer, "jobs.changed", 3); err != nil {
		t.Fatal(err)
	}
	if err := EnsureTopic(ctx, producer, "jobs.changed", 3); err != nil {
		t.Fatalf("EnsureTopic must be idempotent: %v", err)
	}

	occurred := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	src := &fakeSource{}
	for i := range 5 {
		src.pending = append(src.pending, store.OutboxRow{
			ID: int64(i + 1), EventID: "evt-" + string(rune('a'+i)), AggregateID: 42,
			EventType: events.JobCreated, Payload: []byte(`{"job_id":42}`), OccurredAt: occurred,
		})
	}

	relay := &Relay{Source: src, Client: producer, Topic: "jobs.changed", Batch: 2,
		Interval: 10 * time.Millisecond, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	relayCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { relay.Run(relayCtx); close(done) }()

	consumer, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.ConsumeTopics("jobs.changed"),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		t.Fatal(err)
	}
	defer consumer.Close()

	var got []*kgo.Record
	for len(got) < 5 {
		fetches := consumer.PollFetches(ctx)
		if ctx.Err() != nil {
			t.Fatalf("timed out with %d records", len(got))
		}
		fetches.EachRecord(func(r *kgo.Record) { got = append(got, r) })
	}
	stop()
	<-done

	partition := got[0].Partition
	for i, r := range got {
		if string(r.Key) != "42" || r.Partition != partition {
			t.Errorf("record %d: key=%s partition=%d (same job must share a partition)", i, r.Key, r.Partition)
		}
		var env events.Envelope
		if err := json.Unmarshal(r.Value, &env); err != nil {
			t.Fatal(err)
		}
		if env.Type != events.JobCreated || env.Version != 1 || !env.OccurredAt.Equal(occurred) || string(env.Payload) != `{"job_id":42}` {
			t.Errorf("envelope %d = %+v", i, env)
		}
		if env.EventID != "evt-"+string(rune('a'+i)) {
			t.Errorf("order: record %d has event %s", i, env.EventID)
		}
	}
	if src.acked != 5 {
		t.Errorf("acked = %d", src.acked)
	}
}
