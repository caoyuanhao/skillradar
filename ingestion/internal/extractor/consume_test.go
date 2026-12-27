package extractor

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kfake"
	"github.com/twmb/franz-go/pkg/kgo"
)

const topic = "jobs.changed"

// setup starts an in-memory cluster with n records on one partition and a
// group consumer configured like the extractor's.
func setup(t *testing.T, n int) (*kgo.Client, func() *kgo.Client) {
	t.Helper()
	cluster, err := kfake.NewCluster(kfake.NumBrokers(1), kfake.SeedTopics(1, topic))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cluster.Close)
	brokers := cluster.ListenAddrs()
	producer, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.DefaultProduceTopic(topic))
	if err != nil {
		t.Fatal(err)
	}
	defer producer.Close()
	for i := range n {
		if err := producer.ProduceSync(context.Background(), &kgo.Record{Value: []byte(strconv.Itoa(i))}).FirstErr(); err != nil {
			t.Fatal(err)
		}
	}
	newConsumer := func() *kgo.Client {
		c, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.ConsumerGroup("skill-extractor"),
			kgo.ConsumeTopics(topic), kgo.DisableAutoCommit(),
			kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()), kgo.FetchMaxWait(100*time.Millisecond))
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	return newConsumer(), newConsumer
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// run consumes until every record value 0..n-1 was handled successfully, or fails after 10 s.
func run(t *testing.T, client *kgo.Client, n int, handle func(context.Context, []*kgo.Record) error) map[string]int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var mu sync.Mutex
	ok := map[string]int{}
	done := make(chan struct{})
	go func() {
		consumeLoop(ctx, client, func(ctx context.Context, rs []*kgo.Record) error {
			if err := handle(ctx, rs); err != nil {
				return err
			}
			mu.Lock()
			defer mu.Unlock()
			for _, r := range rs {
				ok[string(r.Value)]++
			}
			if len(ok) == n {
				cancel()
			}
			return nil
		}, 10*time.Millisecond, quiet)
		close(done)
	}()
	<-done
	mu.Lock()
	defer mu.Unlock()
	if len(ok) != n {
		t.Fatalf("handled %d of %d records: %v", len(ok), n, ok)
	}
	return ok
}

func TestFailedBatchIsFetchedAgain(t *testing.T) {
	client, _ := setup(t, 5)
	defer client.Close()
	failures := 2
	run(t, client, 5, func(_ context.Context, rs []*kgo.Record) error {
		if failures > 0 {
			failures--
			return errors.New("database unavailable")
		}
		return nil
	})
	if failures != 0 {
		t.Fatalf("handler not retried: %d failures left", failures)
	}
}

func TestOnlyHandledBatchesAreCommitted(t *testing.T) {
	client, newConsumer := setup(t, 3)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	consumeLoop(ctx, client, func(context.Context, []*kgo.Record) error {
		return errors.New("always failing, but fewer than maxBatchAttempts times in 2 s")
	}, time.Second, quiet)
	cancel()
	client.Close()

	// a restarted consumer starts from the uncommitted records
	again := newConsumer()
	defer again.Close()
	run(t, again, 3, func(context.Context, []*kgo.Record) error { return nil })
}

func TestABatchThatNeverSucceedsIsSkipped(t *testing.T) {
	client, newConsumer := setup(t, 3)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var attempts atomic.Int32
	go func() { // stop a moment after the batch was given up on and committed
		for ctx.Err() == nil && attempts.Load() < maxBatchAttempts {
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(500 * time.Millisecond)
		cancel()
	}()
	consumeLoop(ctx, client, func(context.Context, []*kgo.Record) error {
		attempts.Add(1)
		return errors.New("poison event")
	}, time.Millisecond, quiet)
	if n := attempts.Load(); n != maxBatchAttempts {
		t.Fatalf("attempts = %d", n)
	}
	client.Close()
	// skipped means committed: a new consumer has nothing left to read
	again := newConsumer()
	defer again.Close()
	pctx, pcancel := context.WithTimeout(context.Background(), time.Second)
	defer pcancel()
	if n := len(again.PollFetches(pctx).Records()); n != 0 {
		t.Fatalf("%d records after skipping", n)
	}
}
