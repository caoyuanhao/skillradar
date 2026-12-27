// Package worker turns judge.requests messages into judged submissions:
// claim the submission in Postgres, run it in the sandbox, store the verdict,
// announce it on judge.results. A sweeper re-announces work whose message was
// lost and recovers submissions whose worker died, so Kafka delivery can be
// at-most-once without losing submissions.
package worker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"

	"skillradar/judge/internal/sandbox"
)

// Topics and event types.
const (
	TopicRequests = "judge.requests"
	TopicResults  = "judge.results"
	TypeRequested = "judge.requested"
	TypeCompleted = "judge.completed"
)

// Envelope is the wire format shared by every SkillRadar event.
type Envelope struct {
	EventID    string          `json:"event_id"`
	Type       string          `json:"type"`
	Version    int             `json:"version"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
}

// RequestPayload is judge.requested (version 1).
type RequestPayload struct {
	SubmissionID int64 `json:"submission_id"`
}

// CompletedPayload is judge.completed (version 1).
type CompletedPayload struct {
	SubmissionID int64           `json:"submission_id"`
	UserID       int64           `json:"user_id"`
	ProblemID    int64           `json:"problem_id"`
	Verdict      sandbox.Verdict `json:"verdict"`
	Passed       int             `json:"passed"`
	Total        int             `json:"total"`
}

// Judge runs one submission (sandbox.Judge in production).
type Judge interface {
	Run(ctx context.Context, req sandbox.Request) (sandbox.Result, error)
}

// Config tunes the worker.
type Config struct {
	Workers       int           // submissions judged at once
	QueuedGrace   time.Duration // re-announce submissions queued longer than this
	RunningStale  time.Duration // a running submission without a heartbeat for this long lost its worker
	Heartbeat     time.Duration // how often a running submission's heartbeat is refreshed
	SweepEvery    time.Duration
	JobTimeout    time.Duration // upper bound for one submission
	ShutdownGrace time.Duration // how long in-flight submissions may finish on shutdown
}

func (c *Config) defaults() {
	if c.Workers <= 0 {
		c.Workers = 2
	}
	if c.QueuedGrace <= 0 {
		c.QueuedGrace = time.Minute
	}
	if c.JobTimeout <= 0 {
		c.JobTimeout = 10 * time.Minute
	}
	if c.Heartbeat <= 0 {
		c.Heartbeat = 10 * time.Second
	}
	if c.RunningStale <= 0 {
		c.RunningStale = 6 * c.Heartbeat // several missed beats, not one slow query
	}
	if c.SweepEvery <= 0 {
		c.SweepEvery = 30 * time.Second
	}
	if c.ShutdownGrace <= 0 {
		c.ShutdownGrace = 20 * time.Second
	}
}

// Worker consumes judge requests.
type Worker struct {
	Store  *Store
	Judge  Judge
	Kafka  *kgo.Client // consumer of TopicRequests in a group; also produces
	Config Config
	Log    *slog.Logger
}

// NewKafkaClient returns a client in consumer group "judge" for requests.
// Offsets are committed automatically: the database decides what is done.
func NewKafkaClient(brokers []string, extra ...kgo.Opt) (*kgo.Client, error) {
	opts := append([]kgo.Opt{
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup("judge"),
		kgo.ConsumeTopics(TopicRequests),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.ProducerLinger(5 * time.Millisecond),
	}, extra...)
	return kgo.NewClient(opts...)
}

// EnsureTopics creates the judge topics if missing.
func EnsureTopics(ctx context.Context, client *kgo.Client) error {
	resp, err := kadm.NewClient(client).CreateTopics(ctx, 6, -1, nil, TopicRequests, TopicResults)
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

// Run consumes until ctx ends, then gives in-flight submissions
// ShutdownGrace to finish and releases the rest back to the queue.
func (w *Worker) Run(ctx context.Context) error {
	w.Config.defaults()

	// Jobs get their own context: cancelling ctx stops intake, and jobs are
	// cut off only when the shutdown grace runs out.
	jobsCtx, stopJobs := context.WithCancel(context.WithoutCancel(ctx))
	defer stopJobs()

	slots := make(chan struct{}, w.Config.Workers)
	var inflight sync.WaitGroup

	sweepDone := make(chan struct{})
	go func() {
		defer close(sweepDone)
		w.sweepLoop(ctx)
	}()

	for ctx.Err() == nil {
		fetches := w.Kafka.PollRecords(ctx, w.Config.Workers)
		if fetches.IsClientClosed() {
			break
		}
		fetches.EachError(func(topic string, p int32, err error) {
			if !errors.Is(err, context.Canceled) {
				w.Log.Warn("kafka fetch", "topic", topic, "partition", p, "err", err)
			}
		})
		fetches.EachRecord(func(r *kgo.Record) {
			id, ok := w.parse(r)
			if !ok {
				return
			}
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				return // not claimed: the sweeper re-announces it
			}
			inflight.Add(1)
			go func() {
				defer func() { <-slots; inflight.Done() }()
				w.Handle(jobsCtx, id)
			}()
		})
	}

	done := make(chan struct{})
	go func() { inflight.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(w.Config.ShutdownGrace):
		w.Log.Warn("shutdown grace over; releasing in-flight submissions")
		stopJobs()
		<-done
	}
	<-sweepDone
	return nil
}

func (w *Worker) parse(r *kgo.Record) (int64, bool) {
	var e Envelope
	var p RequestPayload
	if err := json.Unmarshal(r.Value, &e); err != nil || e.Type != TypeRequested {
		w.Log.Warn("skipping malformed judge request", "offset", r.Offset, "err", err)
		return 0, false
	}
	if err := json.Unmarshal(e.Payload, &p); err != nil || p.SubmissionID <= 0 {
		w.Log.Warn("skipping judge request without submission", "event", e.EventID)
		return 0, false
	}
	return p.SubmissionID, true
}

// Handle claims and judges one submission. Safe to call for any ID, any
// number of times: only a queued submission is claimed.
func (w *Worker) Handle(ctx context.Context, id int64) {
	job, err := w.Store.Claim(ctx, id)
	if err != nil {
		w.Log.Error("claim failed", "submission", id, "err", err)
		return
	}
	if job == nil {
		return // duplicate message or already judged
	}

	runCtx, cancel := context.WithTimeout(ctx, w.Config.JobTimeout)
	stopBeat := w.heartbeat(runCtx, job)
	res, err := w.Judge.Run(runCtx, job.Request)
	stopBeat()
	cancel()

	// Shutdown cut the job short: hand it back without spending an attempt.
	if ctx.Err() != nil {
		relCtx, relCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer relCancel()
		if err := w.Store.Release(relCtx, job); err != nil {
			w.Log.Error("release failed", "submission", id, "err", err)
		}
		return
	}
	if err != nil { // invalid request: the stored problem or submission is unusable
		res = sandbox.Result{Verdict: sandbox.SE, Message: "cannot judge: " + err.Error(), Total: len(job.Request.Tests)}
	} else if res.Verdict == sandbox.SE && job.Attempt < MaxAttempts {
		if ok, err := w.Store.Retry(ctx, job, res.Message); err != nil {
			w.Log.Error("retry failed", "submission", id, "err", err)
		} else if ok {
			w.Log.Warn("judge failure, will retry", "submission", id, "attempt", job.Attempt, "message", res.Message)
		}
		return
	}

	ok, err := w.Store.Finish(ctx, job, res)
	if err != nil {
		w.Log.Error("store result failed", "submission", id, "err", err)
		return // still running: the sweeper retries it after RunningStale
	}
	if !ok {
		w.Log.Warn("result discarded: attempt superseded", "submission", id, "attempt", job.Attempt)
		return
	}
	w.announce(ctx, CompletedPayload{
		SubmissionID: id, UserID: job.UserID, ProblemID: job.ProblemID,
		Verdict: res.Verdict, Passed: res.Passed, Total: res.Total,
	})
}

// heartbeat refreshes the job's heartbeat until the returned stop is called.
func (w *Worker) heartbeat(ctx context.Context, job *Job) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(w.Config.Heartbeat)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if err := w.Store.Heartbeat(ctx, job); err != nil && ctx.Err() == nil {
					w.Log.Warn("heartbeat failed", "submission", job.SubmissionID, "err", err)
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}

// announce publishes judge.completed. The verdict is already stored, so a
// failed publish only delays the push to the user, who can still read it.
func (w *Worker) announce(ctx context.Context, p CompletedPayload) {
	payload, _ := json.Marshal(p)
	value, _ := json.Marshal(Envelope{
		EventID: newEventID(), Type: TypeCompleted, Version: 1, OccurredAt: time.Now().UTC(), Payload: payload,
	})
	rec := &kgo.Record{Topic: TopicResults, Key: []byte(strconv.FormatInt(p.SubmissionID, 10)), Value: value}
	pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := w.Kafka.ProduceSync(pctx, rec).FirstErr(); err != nil {
		w.Log.Warn("judge.completed not published", "submission", p.SubmissionID, "err", err)
	}
}

// Reannounce publishes judge.requested for submissions (used by the sweeper).
func (w *Worker) Reannounce(ctx context.Context, ids []int64) error {
	recs := make([]*kgo.Record, 0, len(ids))
	for _, id := range ids {
		payload, _ := json.Marshal(RequestPayload{SubmissionID: id})
		value, _ := json.Marshal(Envelope{
			EventID: newEventID(), Type: TypeRequested, Version: 1, OccurredAt: time.Now().UTC(), Payload: payload,
		})
		recs = append(recs, &kgo.Record{Topic: TopicRequests, Key: []byte(strconv.FormatInt(id, 10)), Value: value})
	}
	if len(recs) == 0 {
		return nil
	}
	return w.Kafka.ProduceSync(ctx, recs...).FirstErr()
}

func (w *Worker) sweepLoop(ctx context.Context) {
	t := time.NewTicker(w.Config.SweepEvery)
	defer t.Stop()
	for {
		w.SweepOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// SweepOnce runs one sweep.
func (w *Worker) SweepOnce(ctx context.Context) {
	res, err := w.Store.Sweep(ctx, w.Config.QueuedGrace, w.Config.RunningStale)
	if err != nil {
		if ctx.Err() == nil {
			w.Log.Error("sweep failed", "err", err)
		}
		return
	}
	if len(res.GaveUp) > 0 {
		w.Log.Warn("gave up on submissions", "ids", res.GaveUp)
	}
	if len(res.Reannounce) > 0 {
		w.Log.Info("re-announcing submissions", "ids", res.Reannounce)
		if err := w.Reannounce(ctx, res.Reannounce); err != nil {
			w.Log.Error("re-announce failed; next sweep retries", "err", err)
		}
	}
}

func newEventID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
