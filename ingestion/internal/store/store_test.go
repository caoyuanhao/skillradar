package store

// Integration tests against a real Postgres. They run only when
// TEST_DATABASE_URL points at a database whose name ends in "_test":
//
//	TEST_DATABASE_URL=postgres://skillradar:skillradar@localhost:5432/skillradar_test?sslmode=disable go test ./...

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/ingestion/internal/connector"
	"skillradar/ingestion/internal/db"
	"skillradar/ingestion/internal/diff"
	"skillradar/ingestion/internal/events"
	"skillradar/ingestion/internal/normalize"
)

func testStore(t *testing.T) *Store {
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
	pool, err := db.Open(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE skills.job_skills, skills.job_profiles, skills.taxonomy_versions,
		skills.skills, skills.categories, ingestion.sync_runs, ingestion.outbox, ingestion.job_versions,
		ingestion.jobs, ingestion.companies RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}
	return New(pool)
}

func seedCompany(t *testing.T, s *Store) Company {
	t.Helper()
	ctx := context.Background()
	if _, err := s.UpsertCompanies(ctx, []CompanySeed{{Name: "Acme", ATS: "greenhouse", BoardToken: "acme"}}); err != nil {
		t.Fatal(err)
	}
	cs, err := s.ListCompanies(ctx)
	if err != nil || len(cs) != 1 {
		t.Fatalf("companies: %v %v", cs, err)
	}
	return cs[0]
}

func job(id, title, html string) diff.Fetched {
	j := connector.Job{ExternalID: id, Title: title, Location: "Boston", URL: "https://x/" + id, DescriptionHTML: html}
	text := normalize.HTMLToText(html)
	return diff.Fetched{Job: j, Text: text, Hash: normalize.ContentHash(j.Title, j.Location, text)}
}

func sync(t *testing.T, s *Store, c Company, jobs ...diff.Fetched) SyncStats {
	t.Helper()
	st, err := s.ApplySync(context.Background(), c, "test", time.Now(), jobs, diff.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func outboxTypes(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT event_type FROM ingestion.outbox ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		out = append(out, s)
	}
	return out
}

func jobByExternal(t *testing.T, s *Store, ext string) JobSummary {
	t.Helper()
	jobs, _, err := s.ListJobs(context.Background(), JobFilter{Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range jobs {
		if j.ExternalID == ext {
			return j
		}
	}
	t.Fatalf("job %s not found", ext)
	return JobSummary{}
}

func TestJobLifecycle(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	c := seedCompany(t, s)

	// 1. first sync creates both jobs
	st := sync(t, s, c, job("a", "SWE Intern", "<p>Go</p>"), job("b", "Data Intern", "<p>SQL</p>"))
	if st.Created != 2 || !st.Changed() {
		t.Fatalf("first sync: %+v", st)
	}

	// 2. identical listing: nothing changes, no events
	st = sync(t, s, c, job("a", "SWE Intern", "<p>Go</p>"), job("b", "Data Intern", "<p>SQL</p>"))
	if st.Seen != 2 || st.Changed() {
		t.Fatalf("second sync: %+v", st)
	}

	// 3. a edited, b missing (1st miss)
	st = sync(t, s, c, job("a", "SWE Intern", "<p>Go and Kubernetes</p>"))
	if st.Updated != 1 || st.Missed != 1 {
		t.Fatalf("third sync: %+v", st)
	}
	a := jobByExternal(t, s, "a")
	if a.CurrentVersion != 2 {
		t.Errorf("a version = %d", a.CurrentVersion)
	}
	vs, err := s.ListVersions(ctx, a.ID)
	if err != nil || len(vs) != 2 || vs[0].DescriptionText != "Go" || vs[1].DescriptionText != "Go and Kubernetes" {
		t.Fatalf("versions: %+v %v", vs, err)
	}
	detail, err := s.GetJob(ctx, a.ID)
	if err != nil || detail.DescriptionText != "Go and Kubernetes" {
		t.Fatalf("detail: %+v %v", detail, err)
	}

	// 4. b missing twice more -> closed on the 3rd consecutive miss
	sync(t, s, c, job("a", "SWE Intern", "<p>Go and Kubernetes</p>"))
	st = sync(t, s, c, job("a", "SWE Intern", "<p>Go and Kubernetes</p>"))
	if st.Closed != 1 {
		t.Fatalf("expected b closed: %+v", st)
	}
	if b := jobByExternal(t, s, "b"); b.Status != "CLOSED" || b.ClosedAt == nil {
		t.Fatalf("b = %+v", b)
	}

	// 5. b comes back unchanged -> reopened, no new version
	st = sync(t, s, c, job("a", "SWE Intern", "<p>Go and Kubernetes</p>"), job("b", "Data Intern", "<p>SQL</p>"))
	if st.Reopened != 1 {
		t.Fatalf("expected reopen: %+v", st)
	}
	if b := jobByExternal(t, s, "b"); b.Status != "OPEN" || b.ClosedAt != nil || b.CurrentVersion != 1 {
		t.Fatalf("b after reopen = %+v", b)
	}

	want := []string{events.JobCreated, events.JobCreated, events.JobUpdated, events.JobClosed, events.JobReopened}
	if got := outboxTypes(t, s.Pool()); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("outbox = %v, want %v", got, want)
	}

	var runs int
	_ = s.Pool().QueryRow(ctx, `SELECT count(*) FROM ingestion.sync_runs WHERE status = 'ok'`).Scan(&runs)
	if runs != 6 {
		t.Errorf("sync_runs = %d, want 6", runs)
	}
	got, _ := s.GetCompany(ctx, c.ID)
	if got.LastChangeAt == nil || got.OpenJobs != 2 || got.ConsecutiveFailures != 0 {
		t.Errorf("company bookkeeping: %+v", got)
	}
}

func TestEmptyListingAnomaly(t *testing.T) {
	s := testStore(t)
	c := seedCompany(t, s)
	sync(t, s, c, job("a", "A", "x"), job("b", "B", "y"), job("c", "C", "z"))

	st := sync(t, s, c) // broken response: 0 jobs
	if st.Anomaly == "" || st.Missed != 0 || st.Closed != 0 {
		t.Fatalf("anomaly not detected: %+v", st)
	}
	var status string
	_ = s.Pool().QueryRow(context.Background(), `SELECT status FROM ingestion.sync_runs ORDER BY id DESC LIMIT 1`).Scan(&status)
	if status != "anomaly" {
		t.Errorf("sync_run status = %q", status)
	}
}

func TestJobRefresh(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	c := seedCompany(t, s)
	sync(t, s, c, job("a", "A", "<p>v1</p>"))
	a := jobByExternal(t, s, "a")

	// a direct 404 closes immediately
	st, err := s.ApplyJobRefresh(ctx, a.ID, nil)
	if err != nil || st.Closed != 1 {
		t.Fatalf("refresh 404: %+v %v", st, err)
	}
	// listed again with new content: reopened with a new version
	f := job("ignored-id", "A", "<p>v2</p>")
	st, err = s.ApplyJobRefresh(ctx, a.ID, &f)
	if err != nil || st.Reopened != 1 {
		t.Fatalf("refresh reopen: %+v %v", st, err)
	}
	if got := jobByExternal(t, s, "a"); got.Status != "OPEN" || got.CurrentVersion != 2 {
		t.Fatalf("after refresh: %+v", got)
	}
	if _, err := s.ApplyJobRefresh(ctx, 9999, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown job: %v", err)
	}
}

func TestPublishOutbox(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	c := seedCompany(t, s)
	sync(t, s, c, job("a", "A", "x"), job("b", "B", "y"))

	boom := errors.New("kafka down")
	if _, err := s.PublishOutbox(ctx, 10, func(context.Context, []OutboxRow) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("want publish error, got %v", err)
	}
	var pending, attempts int
	_ = s.Pool().QueryRow(ctx, `SELECT count(*), min(attempts) FROM ingestion.outbox WHERE published_at IS NULL`).Scan(&pending, &attempts)
	if pending != 2 || attempts != 1 {
		t.Fatalf("after failure: pending=%d attempts=%d", pending, attempts)
	}

	var got []OutboxRow
	n, err := s.PublishOutbox(ctx, 1, func(_ context.Context, rows []OutboxRow) error { got = rows; return nil })
	if err != nil || n != 1 || len(got) != 1 || got[0].EventType != events.JobCreated || got[0].EventID == "" {
		t.Fatalf("publish: n=%d rows=%+v err=%v", n, got, err)
	}
	n, _ = s.PublishOutbox(ctx, 10, func(context.Context, []OutboxRow) error { return nil })
	if n != 1 {
		t.Fatalf("second batch = %d", n)
	}
	n, _ = s.PublishOutbox(ctx, 10, func(context.Context, []OutboxRow) error { return nil })
	if n != 0 {
		t.Fatalf("nothing should remain, got %d", n)
	}
}

func TestPruneOutbox(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	c := seedCompany(t, s)
	sync(t, s, c, job("a", "A", "x"), job("b", "B", "y"), job("c", "C", "z"))
	// publish two, leave one unpublished
	if _, err := s.PublishOutbox(ctx, 2, func(context.Context, []OutboxRow) error { return nil }); err != nil {
		t.Fatal(err)
	}
	// age one published row past the cutoff
	if _, err := s.Pool().Exec(ctx, `UPDATE ingestion.outbox SET published_at = now() - interval '8 days'
		WHERE id = (SELECT min(id) FROM ingestion.outbox)`); err != nil {
		t.Fatal(err)
	}
	// make the unpublished row old too: it must survive anyway
	if _, err := s.Pool().Exec(ctx, `UPDATE ingestion.outbox SET occurred_at = now() - interval '30 days'
		WHERE published_at IS NULL`); err != nil {
		t.Fatal(err)
	}

	n, err := s.PruneOutbox(ctx, time.Now().Add(-7*24*time.Hour), 1)
	if err != nil || n != 1 {
		t.Fatalf("pruned %d rows, err %v; want 1", n, err)
	}
	var published, unpublished int
	_ = s.Pool().QueryRow(ctx, `SELECT count(*) FILTER (WHERE published_at IS NOT NULL),
		count(*) FILTER (WHERE published_at IS NULL) FROM ingestion.outbox`).Scan(&published, &unpublished)
	if published != 1 || unpublished != 1 {
		t.Fatalf("after prune: published=%d unpublished=%d, want 1 and 1", published, unpublished)
	}
}

func TestCompaniesScheduling(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	seeds := []CompanySeed{{Name: "A", ATS: "greenhouse", BoardToken: "a"}, {Name: "B", ATS: "lever", BoardToken: "b", Tier: "hot"}}
	if n, err := s.UpsertCompanies(ctx, seeds); err != nil || n != 2 {
		t.Fatalf("insert: %d %v", n, err)
	}
	seeds[0].Name = "A renamed"
	if n, err := s.UpsertCompanies(ctx, seeds); err != nil || n != 0 {
		t.Fatalf("re-seed should insert 0: %d %v", n, err)
	}

	now := time.Now()
	due, err := s.DueCompanies(ctx, now, 10)
	if err != nil || len(due) != 2 {
		t.Fatalf("due: %v %v", due, err)
	}
	if err := s.ScheduleNext(ctx, due[0].ID, now.Add(time.Hour), "cold"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordFailure(ctx, due[1].ID, "test", now, now, errors.New("HTTP 500"), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if due, _ = s.DueCompanies(ctx, now, 10); len(due) != 0 {
		t.Fatalf("nothing should be due: %+v", due)
	}
	all, _ := s.ListCompanies(ctx)
	byName := map[string]Company{}
	for _, c := range all {
		byName[c.Name] = c
	}
	if byName["A renamed"].Tier != "cold" {
		t.Errorf("A = %+v", byName["A renamed"])
	}
	if b := byName["B"]; b.Tier != "hot" || b.ConsecutiveFailures != 1 || b.LastError == nil {
		t.Errorf("B = %+v", b)
	}

	// deactivated companies are never due again
	if err := s.Deactivate(ctx, byName["B"].ID, "board gone"); err != nil {
		t.Fatal(err)
	}
	if due, _ = s.DueCompanies(ctx, now.Add(48*time.Hour), 10); len(due) != 1 || due[0].Name != "A renamed" {
		t.Fatalf("deactivated company still due: %+v", due)
	}
}

// Giving up on a board needs its 404s only: other failures neither count nor
// end the streak, a successful sync does.
func TestNotFoundStreak(t *testing.T) {
	s := testStore(t)
	c := seedCompany(t, s)
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	notFound := fmt.Errorf("list greenhouse/acme: %w", connector.ErrNotFound)
	check := func(what string, hour int, failure error, wantCount, wantSinceHour int) {
		t.Helper()
		at := t0.Add(time.Duration(hour) * time.Hour)
		got, err := s.RecordFailure(context.Background(), c.ID, "test", at, at, failure, at.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		var since time.Time
		if wantCount > 0 {
			since = t0.Add(time.Duration(wantSinceHour) * time.Hour)
		}
		if got.Count != wantCount || !got.Since.Equal(since) {
			t.Errorf("%s: %+v, want %d since %v", what, got, wantCount, since)
		}
	}
	check("a 5xx before any 404", 0, errors.New("HTTP 500"), 0, 0)
	check("first 404", 1, notFound, 1, 1)
	check("a timeout in between", 2, errors.New("timeout"), 1, 1)
	check("second 404", 48, notFound, 2, 1)
	sync(t, s, c, job("a", "SWE", "<p>Go</p>"))
	check("404 after a successful sync", 72, notFound, 1, 72)
}

// closedJobs returns external_id -> (closed_at == last_seen_at) for closed jobs.
func closedJobs(t *testing.T, s *Store, companyID int64) map[string]bool {
	t.Helper()
	rows, err := s.Pool().Query(context.Background(), `SELECT external_id, closed_at = last_seen_at
		FROM ingestion.jobs WHERE company_id = $1 AND status = 'CLOSED'`, companyID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for rows.Next() {
		var id string
		var atLastSeen bool
		if err := rows.Scan(&id, &atLastSeen); err != nil {
			t.Fatal(err)
		}
		out[id] = atLastSeen
	}
	return out
}

func closedEvents(t *testing.T, s *Store) int {
	t.Helper()
	var n int
	if err := s.Pool().QueryRow(context.Background(),
		`SELECT count(*) FROM ingestion.outbox WHERE event_type = 'job.closed'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestClosedAtIsLastSeen(t *testing.T) {
	s := testStore(t)
	c := seedCompany(t, s)
	sync(t, s, c, job("a", "A", "x"), job("b", "B", "y"))
	for range 3 {
		sync(t, s, c, job("a", "A", "x"))
	}
	if got := closedJobs(t, s, c.ID); len(got) != 1 || !got["b"] {
		t.Fatalf("closed: %v", got)
	}
}

func TestEmptyBoardClosesJobsOnceTheGuardExpires(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	c := seedCompany(t, s)
	sync(t, s, c, job("a", "A", "x"), job("b", "B", "y"), job("c", "C", "z"))
	// the board has been empty for over a week
	if _, err := s.Pool().Exec(ctx, `UPDATE ingestion.jobs SET last_seen_at = now() - interval '8 days'`); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if st := sync(t, s, c); st.Anomaly != "" {
			t.Fatalf("guard still holding: %+v", st)
		}
	}
	if got := closedJobs(t, s, c.ID); len(got) != 3 || !got["a"] || !got["b"] || !got["c"] {
		t.Fatalf("closed: %v", got)
	}
}

func TestDeactivateClosesOpenJobs(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	c := seedCompany(t, s)
	sync(t, s, c, job("a", "A", "x"), job("b", "B", "y"))
	before := closedEvents(t, s)

	if err := s.Deactivate(ctx, c.ID, "deactivated: board not found"); err != nil {
		t.Fatal(err)
	}
	if got := closedJobs(t, s, c.ID); len(got) != 2 || !got["a"] || !got["b"] {
		t.Fatalf("closed: %v", got)
	}
	if n := closedEvents(t, s) - before; n != 2 {
		t.Errorf("job.closed events = %d", n)
	}
	var active bool
	_ = s.Pool().QueryRow(ctx, `SELECT active FROM ingestion.companies WHERE id = $1`, c.ID).Scan(&active)
	if active {
		t.Error("company still active")
	}
}

func TestCloseJobsOfInactive(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	c := seedCompany(t, s)
	sync(t, s, c, job("a", "A", "x"), job("b", "B", "y"))
	// deactivated by an older version that left its jobs open
	if _, err := s.Pool().Exec(ctx, `UPDATE ingestion.companies SET active = false WHERE id = $1`, c.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := s.CloseJobsOfInactive(ctx); err != nil || n != 2 {
		t.Fatalf("closed %d, %v", n, err)
	}
	if n, err := s.CloseJobsOfInactive(ctx); err != nil || n != 0 {
		t.Fatalf("second run closed %d, %v", n, err)
	}
	if got := closedJobs(t, s, c.ID); len(got) != 2 || !got["a"] {
		t.Fatalf("closed: %v", got)
	}
}
