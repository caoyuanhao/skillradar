package worker

// Integration tests against Postgres (TEST_DATABASE_URL, a *_test database)
// with core-api's migrations applied, and an in-memory Kafka (kfake). The
// sandbox is faked: these tests are about queueing, claiming and recovery.
//
//	TEST_DATABASE_URL=postgres://skillradar:skillradar@localhost:5432/skillradar_test?sslmode=disable go test ./internal/worker/

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kfake"
	"github.com/twmb/franz-go/pkg/kgo"

	"skillradar/judge/internal/sandbox"
)

// fakeJudge returns scripted verdicts in order (the last one repeats).
type fakeJudge struct {
	mu       sync.Mutex
	verdicts []sandbox.Verdict
	calls    atomic.Int32
	block    chan struct{} // if set, Run waits for it or ctx
	last     sandbox.Request
}

func (f *fakeJudge) Run(ctx context.Context, req sandbox.Request) (sandbox.Result, error) {
	n := int(f.calls.Add(1))
	f.mu.Lock()
	f.last = req
	v := f.verdicts[min(n, len(f.verdicts))-1]
	f.mu.Unlock()
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return sandbox.Result{Verdict: sandbox.SE, Message: "cancelled"}, nil
		}
	}
	res := sandbox.Result{Verdict: v, Total: len(req.Tests), TimeMillis: 12, MemoryKB: 3456}
	for i := range req.Tests {
		tv := sandbox.AC
		if v != sandbox.AC && i == len(req.Tests)-1 {
			tv = v
		}
		res.Tests = append(res.Tests, sandbox.TestResult{
			ID: i + 1, Verdict: tv, Output: "out-" + req.Tests[i].Input, Stderr: "err-" + req.Tests[i].Input,
			Reason: "line 1 differs",
		})
		if tv == sandbox.AC {
			res.Passed++
		}
	}
	if v == sandbox.SE {
		res.Tests, res.Passed, res.Message = nil, 0, "docker unavailable"
	}
	return res, nil
}

type env struct {
	db      *pgxpool.Pool
	cluster *kfake.Cluster
	worker  *Worker
	judge   *fakeJudge
	user    int64
	problem int64
}

func setup(t *testing.T, verdicts ...sandbox.Verdict) *env {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.HasSuffix(strings.TrimPrefix(u.Path, "/"), "_test") {
		t.Fatalf("refusing to run: TEST_DATABASE_URL must name a *_test database (got %q)", u.Path)
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	migrate(t, db)

	cluster, err := kfake.NewCluster(kfake.NumBrokers(1), kfake.SeedTopics(6, TopicRequests, TopicResults))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cluster.Close)
	client, err := NewKafkaClient(cluster.ListenAddrs())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	if len(verdicts) == 0 {
		verdicts = []sandbox.Verdict{sandbox.AC}
	}
	e := &env{db: db, cluster: cluster, judge: &fakeJudge{verdicts: verdicts}}
	e.worker = &Worker{
		Store: &Store{DB: db}, Judge: e.judge, Kafka: client,
		Config: Config{Workers: 2, SweepEvery: 50 * time.Millisecond, ShutdownGrace: time.Second},
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	e.worker.Config.defaults()

	if err := db.QueryRow(ctx, `INSERT INTO core.users (email, password_hash) VALUES ($1, 'x') RETURNING id`,
		"w"+newEventID()[:8]+"@example.invalid").Scan(&e.user); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `
		INSERT INTO practice.problems (slug, title, difficulty, origin, status, time_limit_ms, memory_limit_mb, checker)
		VALUES ($1, 'Sum', 'easy', 'manual', 'published', 2000, 128, '{"mode":"float","epsilon":0.001}') RETURNING id`,
		"sum-"+newEventID()[:8]).Scan(&e.problem); err != nil {
		t.Fatal(err)
	}
	for i, sample := range []bool{true, false} {
		if _, err := db.Exec(ctx, `INSERT INTO practice.test_cases (problem_id, ordinal, input, expected, is_sample)
			VALUES ($1, $2, $3, '3', $4)`, e.problem, i+1, []string{"sample-in", "hidden-in"}[i], sample); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

var migrateOnce sync.Once

// migrate applies core-api's Flyway migrations (plain SQL) to fresh schemas, as
// Flyway would with default schema "core".
func migrate(t *testing.T, db *pgxpool.Pool) {
	var failed error
	migrateOnce.Do(func() {
		ctx := context.Background()
		files, _ := filepath.Glob("../../../core-api/src/main/resources/db/migration/V*.sql")
		sort.Slice(files, func(i, j int) bool { return version(files[i]) < version(files[j]) })
		if len(files) == 0 {
			failed = os.ErrNotExist
			return
		}
		conn, err := db.Acquire(ctx)
		if err != nil {
			failed = err
			return
		}
		defer conn.Release()
		if _, err := conn.Exec(ctx, `DROP SCHEMA IF EXISTS practice, interview, core CASCADE;
			CREATE SCHEMA core; SET search_path TO core, public`); err != nil {
			failed = err
			return
		}
		for _, f := range files {
			sql, err := os.ReadFile(f)
			if err == nil {
				_, err = conn.Exec(ctx, string(sql))
			}
			if err != nil {
				failed = err
				t.Logf("migration %s: %v", filepath.Base(f), err)
				return
			}
		}
		_, _ = conn.Exec(ctx, "RESET search_path")
	})
	if failed != nil {
		t.Fatal(failed)
	}
}

func version(path string) int {
	base := filepath.Base(path)
	n := 0
	for _, c := range base[1:] {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func (e *env) submit(t *testing.T) int64 {
	t.Helper()
	var id int64
	if err := e.db.QueryRow(context.Background(), `INSERT INTO practice.submissions (user_id, problem_id, language, source)
		VALUES ($1, $2, 'python', 'print(3)') RETURNING id`, e.user, e.problem).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

type row struct {
	Status, Verdict string
	Attempts        int
	Results         []TestSummary
	Message         string
}

func (e *env) row(t *testing.T, id int64) row {
	t.Helper()
	var r row
	var verdict, message *string
	var results []byte
	if err := e.db.QueryRow(context.Background(), `SELECT status, verdict, attempts, results, message
		FROM practice.submissions WHERE id = $1`, id).Scan(&r.Status, &verdict, &r.Attempts, &results, &message); err != nil {
		t.Fatal(err)
	}
	if verdict != nil {
		r.Verdict = *verdict
	}
	if message != nil {
		r.Message = *message
	}
	if results != nil {
		if err := json.Unmarshal(results, &r.Results); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestEndToEndThroughKafka(t *testing.T) {
	e := setup(t, sandbox.WA)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.worker.Run(ctx) }()

	id := e.submit(t)
	if err := e.worker.Reannounce(ctx, []int64{id}); err != nil { // as core-api would publish
		t.Fatal(err)
	}
	waitFor(t, "verdict", func() bool { return e.row(t, id).Status == "done" })
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	r := e.row(t, id)
	if r.Verdict != "WA" || r.Attempts != 1 || len(r.Results) != 2 {
		t.Fatalf("row: %+v", r)
	}
	// Problem settings reached the judge.
	if req := e.judge.last; req.TimeLimitMillis != 2000 || req.MemoryLimitMB != 128 || req.Checker.Mode != "float" || req.Checker.Epsilon != 0.001 {
		t.Fatalf("request: %+v", req)
	}
	// Samples show output; hidden tests reveal nothing about their input.
	if s := r.Results[0]; !s.Sample || s.Output != "out-sample-in" || s.Stderr != "err-sample-in" {
		t.Fatalf("sample: %+v", s)
	}
	if h := r.Results[1]; h.Sample || h.Output != "" || h.Stderr != "" || h.Reason != "" || h.Verdict != "WA" {
		t.Fatalf("hidden test leaked: %+v", h)
	}

	// judge.completed was published.
	reader, err := kgo.NewClient(kgo.SeedBrokers(e.cluster.ListenAddrs()...), kgo.ConsumeTopics(TopicResults),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	pctx, pcancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer pcancel()
	fetches := reader.PollFetches(pctx)
	var got []CompletedPayload
	fetches.EachRecord(func(r *kgo.Record) {
		var env Envelope
		var p CompletedPayload
		_ = json.Unmarshal(r.Value, &env)
		_ = json.Unmarshal(env.Payload, &p)
		if env.Type == TypeCompleted {
			got = append(got, p)
		}
	})
	want := CompletedPayload{SubmissionID: id, UserID: e.user, ProblemID: e.problem, Verdict: sandbox.WA, Passed: 1, Total: 2}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("judge.completed: %+v, want %+v", got, want)
	}
}

func TestUnitTestedProblem(t *testing.T) {
	e := setup(t, sandbox.WA)
	ctx := context.Background()
	if _, err := e.db.Exec(ctx, `INSERT INTO practice.unit_tests (problem_id, language, starter, tests)
		VALUES ($1, 'python', 'def f(): ...', 'import unittest')`, e.problem); err != nil {
		t.Fatal(err)
	}
	id := e.submit(t)
	e.worker.Handle(ctx, id)
	if got := e.judge.last; got.UnitTests != "import unittest" || !got.RunAll {
		t.Fatalf("judged with test file %q, run all: %v", got.UnitTests, got.RunAll)
	}
	r := e.row(t, id)
	if len(r.Results) != 2 || r.Results[0].Name != "sample-in" || r.Results[0].Stderr == "" {
		t.Fatalf("a sample test shows its name and what went wrong: %+v", r.Results)
	}
	if h := r.Results[1]; h.Name != "" || h.Stderr != "" || h.Reason != "" {
		t.Fatalf("a hidden test's name or output leaked: %+v", h)
	}
	// Ordinary problems stop at the first failure and have no names: their
	// sample inputs stay out of the results.
	e = setup(t)
	id = e.submit(t)
	e.worker.Handle(ctx, id)
	if r := e.row(t, id); e.judge.last.UnitTests != "" || e.judge.last.RunAll || r.Results[0].Name != "" {
		t.Fatalf("%+v", r)
	}
}

func TestDuplicateMessagesJudgeOnce(t *testing.T) {
	e := setup(t)
	id := e.submit(t)
	ctx := context.Background()
	e.worker.Handle(ctx, id)
	e.worker.Handle(ctx, id)
	if n := e.judge.calls.Load(); n != 1 {
		t.Fatalf("judged %d times", n)
	}
	if r := e.row(t, id); r.Verdict != "AC" || r.Attempts != 1 {
		t.Fatalf("row: %+v", r)
	}
	e.worker.Handle(ctx, 999_999_999) // unknown: ignored
}

func TestSystemErrorIsRetriedThenSucceeds(t *testing.T) {
	e := setup(t, sandbox.SE, sandbox.AC)
	ctx := context.Background()
	id := e.submit(t)
	e.worker.Handle(ctx, id)
	if r := e.row(t, id); r.Status != "queued" || r.Attempts != 1 || r.Message != "docker unavailable" {
		t.Fatalf("after SE: %+v", r)
	}
	// The sweeper re-announces it once the grace period has passed.
	res, err := e.worker.Store.Sweep(ctx, 0, time.Hour)
	if err != nil || !contains(res.Reannounce, id) {
		t.Fatalf("sweep: %+v %v", res, err)
	}
	e.worker.Handle(ctx, id)
	if r := e.row(t, id); r.Verdict != "AC" || r.Attempts != 2 {
		t.Fatalf("after retry: %+v", r)
	}
}

func TestSystemErrorGivesUpAfterMaxAttempts(t *testing.T) {
	e := setup(t, sandbox.SE)
	ctx := context.Background()
	id := e.submit(t)
	for range MaxAttempts {
		e.worker.Handle(ctx, id)
	}
	if r := e.row(t, id); r.Status != "done" || r.Verdict != "SE" || r.Attempts != MaxAttempts {
		t.Fatalf("row: %+v", r)
	}
}

func TestStaleRunningIsRecovered(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	id := e.submit(t)
	old, err := e.worker.Store.Claim(ctx, id) // a worker that then dies
	if err != nil || old == nil {
		t.Fatal(err)
	}
	res, err := e.worker.Store.Sweep(ctx, time.Hour, 0)
	if err != nil || !contains(res.Reannounce, id) {
		t.Fatalf("sweep: %+v %v", res, err)
	}
	e.worker.Handle(ctx, id) // attempt 2 finishes
	// The presumed-dead worker comes back: its result must not overwrite.
	ok, err := e.worker.Store.Finish(ctx, old, sandbox.Result{Verdict: sandbox.WA})
	if err != nil || ok {
		t.Fatalf("stale finish applied: %v %v", ok, err)
	}
	if r := e.row(t, id); r.Verdict != "AC" || r.Attempts != 2 {
		t.Fatalf("row: %+v", r)
	}
}

func TestSweepGivesUpOnStaleLastAttempt(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	id := e.submit(t)
	if _, err := e.db.Exec(ctx, `UPDATE practice.submissions SET status = 'running', attempts = $2,
		started_at = now() - interval '1 hour' WHERE id = $1`, id, MaxAttempts); err != nil {
		t.Fatal(err)
	}
	res, err := e.worker.Store.Sweep(ctx, time.Minute, time.Minute)
	if err != nil || !contains(res.GaveUp, id) {
		t.Fatalf("sweep: %+v %v", res, err)
	}
	if r := e.row(t, id); r.Verdict != "SE" || !strings.Contains(r.Message, "failed 3 times") {
		t.Fatalf("row: %+v", r)
	}
}

func TestShutdownReleasesWithoutSpendingAnAttempt(t *testing.T) {
	e := setup(t)
	e.judge.block = make(chan struct{}) // never finishes on its own
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.worker.Run(ctx) }()

	id := e.submit(t)
	if err := e.worker.Reannounce(ctx, []int64{id}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "claim", func() bool { return e.row(t, id).Status == "running" })
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("worker did not stop")
	}
	if r := e.row(t, id); r.Status != "queued" || r.Attempts != 0 {
		t.Fatalf("row: %+v", r)
	}
	// Due for re-announcement immediately.
	res, err := e.worker.Store.Sweep(context.Background(), time.Minute, time.Hour)
	if err != nil || !contains(res.Reannounce, id) {
		t.Fatalf("sweep: %+v %v", res, err)
	}
}

func TestSweeperPicksUpLostMessages(t *testing.T) {
	e := setup(t)
	e.worker.Config.QueuedGrace = 100 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.worker.Run(ctx) }()
	defer func() { cancel(); <-done }()

	id := e.submit(t) // never announced
	waitFor(t, "sweeper to judge it", func() bool { return e.row(t, id).Status == "done" })
}

func contains(xs []int64, x int64) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func TestHeartbeatDecidesWhenRunningIsStale(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	id := e.submit(t)
	job, err := e.worker.Store.Claim(ctx, id)
	if err != nil || job == nil {
		t.Fatalf("claim: %v %v", job, err)
	}
	// a long run that is still beating is left alone
	if _, err := e.db.Exec(ctx, `UPDATE practice.submissions SET started_at = now() - interval '1 hour' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := e.worker.Store.Heartbeat(ctx, job); err != nil {
		t.Fatal(err)
	}
	res, err := e.worker.Store.Sweep(ctx, time.Hour, time.Minute)
	if err != nil || contains(res.Reannounce, id) {
		t.Fatalf("fresh heartbeat swept: %+v %v", res, err)
	}
	// the worker died: no beat for longer than RunningStale
	if _, err := e.db.Exec(ctx, `UPDATE practice.submissions SET heartbeat_at = now() - interval '2 minutes' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	res, err = e.worker.Store.Sweep(ctx, time.Hour, time.Minute)
	if err != nil || !contains(res.Reannounce, id) {
		t.Fatalf("stale heartbeat not swept: %+v %v", res, err)
	}
	// the dead worker's attempt can no longer keep the job alive
	if err := e.worker.Store.Heartbeat(ctx, job); err != nil {
		t.Fatal(err)
	}
	var hb *time.Time
	if err := e.db.QueryRow(ctx, `SELECT heartbeat_at FROM practice.submissions WHERE id = $1`, id).Scan(&hb); err != nil || hb != nil {
		t.Fatalf("heartbeat after requeue: %v %v", hb, err)
	}
}
