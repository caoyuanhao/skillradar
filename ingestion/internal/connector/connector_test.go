package connector

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Fixtures mirror the real API shapes (verified against live endpoints)
// but use synthetic content.

const ghList = `{"jobs":[
 {"id":101,"title":" Software Engineer Intern ","updated_at":"2026-11-09T09:48:09-05:00",
  "first_published":"2026-11-03T11:27:16-05:00","absolute_url":"https://boards.example/acme/jobs/101",
  "content":"&lt;p&gt;Build &amp;amp; ship.&lt;/p&gt;&lt;ul&gt;&lt;li&gt;Go&lt;/li&gt;&lt;/ul&gt;",
  "location":{"name":"Boston, MA"},"departments":[{"name":"Engineering"},{"name":"Platform"}]}
],"meta":{"total":1}}`

const leverList = `[{"id":"a1b2","text":"Backend Engineer","hostedUrl":"https://jobs.example/acme/a1b2",
 "description":"<p>Intro</p>","additional":"<p>Pay range</p>","createdAt":1792767640768,
 "lists":[{"text":"What You'll Do","content":"<li>APIs</li><li>Kafka</li>"}],
 "categories":{"location":"New York, NY","allLocations":["New York, NY","Remote"],"team":"Payments","department":"Engineering"}}]`

const ashbyList = `{"apiVersion":"1","jobs":[
 {"id":"u-1","title":"ML Engineer","department":"Product","team":"Engineering","location":"Remote",
  "secondaryLocations":[{"location":"London"}],"publishedAt":"2021-04-27T20:13:45.158+00:00",
  "jobUrl":"https://jobs.example/acme/u-1","descriptionHtml":"<p>Train models</p>","isListed":true},
 {"id":"u-2","title":"Hidden","isListed":false}
]}`

func testClient() *HTTPClient {
	cfg := DefaultHTTPClientConfig()
	cfg.RequestsPerSec = 1000
	c := NewHTTPClient(cfg)
	c.sleep = func(context.Context, time.Duration) error { return nil }
	return c
}

func serve(t *testing.T, routes map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestGreenhouse(t *testing.T) {
	srv := serve(t, map[string]string{"/acme/jobs": ghList, "/acme/jobs/101": strings.TrimSuffix(strings.TrimPrefix(ghList, `{"jobs":[`), `],"meta":{"total":1}}`)})
	g := &Greenhouse{Client: testClient(), BaseURL: srv.URL}

	jobs, err := g.ListJobs(context.Background(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 {
		t.Fatalf("got %d jobs", len(jobs))
	}
	j := jobs[0]
	if j.ExternalID != "101" || j.Title != "Software Engineer Intern" || j.Location != "Boston, MA" ||
		j.Department != "Engineering, Platform" {
		t.Errorf("unexpected job: %+v", j)
	}
	if j.DescriptionHTML != "<p>Build &amp; ship.</p><ul><li>Go</li></ul>" {
		t.Errorf("content not unescaped once: %q", j.DescriptionHTML)
	}
	if j.PublishedAt == nil || j.PublishedAt.Format(time.RFC3339) != "2026-11-03T16:27:16Z" {
		t.Errorf("published = %v", j.PublishedAt)
	}

	if _, err := g.GetJob(context.Background(), "acme", "101"); err != nil {
		t.Errorf("GetJob: %v", err)
	}
	if _, err := g.GetJob(context.Background(), "acme", "999"); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetJob missing: want ErrNotFound, got %v", err)
	}
	if _, err := g.ListJobs(context.Background(), "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown board: want ErrNotFound, got %v", err)
	}
}

func TestLever(t *testing.T) {
	srv := serve(t, map[string]string{"/acme": leverList})
	l := &Lever{Client: testClient(), BaseURL: srv.URL}

	jobs, err := l.ListJobs(context.Background(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	j := jobs[0]
	if j.ExternalID != "a1b2" || j.Location != "New York, NY; Remote" || j.Department != "Engineering / Payments" {
		t.Errorf("unexpected job: %+v", j)
	}
	want := "<p>Intro</p><h3>What You&#39;ll Do</h3><ul><li>APIs</li><li>Kafka</li></ul><p>Pay range</p>"
	if j.DescriptionHTML != want {
		t.Errorf("description:\n got %q\nwant %q", j.DescriptionHTML, want)
	}
	if j.PublishedAt == nil || j.PublishedAt.Year() != 2026 {
		t.Errorf("published = %v", j.PublishedAt)
	}
}

func TestAshby(t *testing.T) {
	srv := serve(t, map[string]string{"/acme": ashbyList})
	a := &Ashby{Client: testClient(), BaseURL: srv.URL}

	jobs, err := a.ListJobs(context.Background(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 {
		t.Fatalf("unlisted job not filtered: %d jobs", len(jobs))
	}
	j := jobs[0]
	if j.Location != "Remote; London" || j.Department != "Product / Engineering" || j.PublishedAt == nil {
		t.Errorf("unexpected job: %+v", j)
	}
	if _, err := a.GetJob(context.Background(), "acme", "u-1"); err != nil {
		t.Errorf("GetJob: %v", err)
	}
	if _, err := a.GetJob(context.Background(), "acme", "u-2"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unlisted GetJob: want ErrNotFound, got %v", err)
	}
}

// Ashby has no single-job endpoint, so GetJob infers "gone" from the listing,
// and a refresh closes the job on ErrNotFound at once. A board that is empty
// or missing says nothing about one job and must not look like "gone".
func TestAshbyGetJobNeedsAListingToCallAJobGone(t *testing.T) {
	srv := serve(t, map[string]string{
		"/acme":    ashbyList,
		"/empty":   `{"apiVersion":"1","jobs":[]}`,
		"/no-list": `{"apiVersion":"1"}`,
	})
	a := &Ashby{Client: testClient(), BaseURL: srv.URL}
	for _, tc := range []struct {
		name, board string
		gone        bool
	}{
		{"other jobs are listed, this one is not", "acme", true},
		{"the board lists nothing", "empty", false},
		{"the response has no job list", "no-list", false},
		{"the whole board is 404", "no-such-board", false},
	} {
		j, err := a.GetJob(context.Background(), tc.board, "u-9")
		if err == nil {
			t.Errorf("%s: got job %+v", tc.name, j)
		} else if errors.Is(err, ErrNotFound) != tc.gone {
			t.Errorf("%s: want gone=%v, got %v", tc.name, tc.gone, err)
		}
	}
}

func TestHTTPClientRetries(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
		case 2:
			w.WriteHeader(http.StatusBadGateway)
		default:
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	defer srv.Close()

	c := testClient()
	var slept []time.Duration
	c.sleep = func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil }

	var v struct{ OK bool }
	if err := c.GetJSON(context.Background(), srv.URL, &v); err != nil || !v.OK {
		t.Fatalf("err=%v v=%+v", err, v)
	}
	if calls.Load() != 3 {
		t.Errorf("calls = %d, want 3", calls.Load())
	}
	if len(slept) != 2 || slept[0] != time.Second {
		t.Errorf("backoff = %v (first should honour Retry-After: 1s)", slept)
	}
}

func TestHTTPClientGivesUp(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	var v any
	err := testClient().GetJSON(context.Background(), srv.URL, &v)
	var se *StatusError
	if !errors.As(err, &se) || se.Code != 503 {
		t.Fatalf("want StatusError 503, got %v", err)
	}
	if calls.Load() != 4 {
		t.Errorf("calls = %d, want 1 + 3 retries", calls.Load())
	}
}

func TestHTTPClientNoRetryOn4xx(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	var v any
	if err := testClient().GetJSON(context.Background(), srv.URL, &v); err == nil {
		t.Fatal("expected error")
	}
	if calls.Load() != 1 {
		t.Errorf("4xx was retried: %d calls", calls.Load())
	}
}

func TestHTTPClientBodyLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"pad":"` + strings.Repeat("x", 100) + `"}`))
	}))
	defer srv.Close()
	c := testClient()
	c.cfg.MaxBodyBytes = 50
	var v any
	if err := c.GetJSON(context.Background(), srv.URL, &v); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("want size error, got %v", err)
	}
}
