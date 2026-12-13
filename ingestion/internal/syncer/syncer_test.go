package syncer

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"skillradar/ingestion/internal/connector"
	"skillradar/ingestion/internal/diff"
	"skillradar/ingestion/internal/normalize"
	"skillradar/ingestion/internal/store"
)

type fakeConn struct {
	jobs   []connector.Job
	one    *connector.Job
	err    error
	boards []string
}

func (f *fakeConn) ATS() string { return "greenhouse" }
func (f *fakeConn) ListJobs(_ context.Context, board string) ([]connector.Job, error) {
	f.boards = append(f.boards, board)
	return f.jobs, f.err
}
func (f *fakeConn) GetJob(_ context.Context, board, id string) (*connector.Job, error) {
	f.boards = append(f.boards, board+"/"+id)
	return f.one, f.err
}

type fakeStore struct {
	synced    []diff.Fetched
	trigger   string
	refreshed *diff.Fetched
	refreshID int64
	refreshes int
	err       error
}

func (f *fakeStore) ApplySync(_ context.Context, _ store.Company, trigger string, _ time.Time, fetched []diff.Fetched,
	_ diff.Options) (store.SyncStats, error) {
	f.synced, f.trigger = fetched, trigger
	return store.SyncStats{Fetched: len(fetched), Created: len(fetched)}, f.err
}

func (f *fakeStore) JobRef(_ context.Context, id int64) (store.Company, string, error) {
	if id == 404 {
		return store.Company{}, "", store.ErrNotFound
	}
	return store.Company{ID: 1, Name: "Acme", ATS: "greenhouse", BoardToken: "acme"}, "ext-7", nil
}

func (f *fakeStore) ApplyJobRefresh(_ context.Context, id int64, fetched *diff.Fetched) (store.SyncStats, error) {
	f.refreshID, f.refreshed = id, fetched
	f.refreshes++
	return store.SyncStats{}, nil
}

func newSyncer(c *fakeConn, s *fakeStore) *Syncer {
	return &Syncer{Store: s, Connectors: connector.NewRegistry(c), Options: diff.DefaultOptions(),
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

var acme = store.Company{ID: 1, Name: "Acme", ATS: "greenhouse", BoardToken: "acme"}

func TestSyncNormalizesAndHashes(t *testing.T) {
	c := &fakeConn{jobs: []connector.Job{
		{ExternalID: "1", Title: "SWE", Location: "Boston", DescriptionHTML: "<p>Go &amp; <b>Kafka</b></p><script>x()</script>"},
		{ExternalID: "2", Title: "SWE", Location: "Boston", DescriptionHTML: "<p>Go &amp; <b>Kafka</b></p>"},
	}}
	s := &fakeStore{}
	stats, err := newSyncer(c, s).SyncCompany(context.Background(), acme, "schedule")
	if err != nil {
		t.Fatal(err)
	}
	if stats.Fetched != 2 || s.trigger != "schedule" || c.boards[0] != "acme" {
		t.Fatalf("stats %+v trigger %q boards %v", stats, s.trigger, c.boards)
	}
	f := s.synced[0]
	if strings.Contains(f.Text, "<") || !strings.Contains(f.Text, "Go & Kafka") || strings.Contains(f.Text, "x()") {
		t.Fatalf("text not normalized: %q", f.Text)
	}
	if f.Hash != normalize.ContentHash("SWE", "Boston", f.Text) {
		t.Fatal("hash does not cover title, location and text")
	}
	// Markup that renders to the same text hashes the same: no spurious "updated" events.
	if s.synced[0].Hash != s.synced[1].Hash {
		t.Fatal("script-only difference changed the content hash")
	}
}

func TestSyncErrors(t *testing.T) {
	boom := errors.New("502 from ATS")
	s := &fakeStore{}
	if _, err := newSyncer(&fakeConn{err: boom}, s).SyncCompany(context.Background(), acme, "manual"); !errors.Is(err, boom) ||
		!strings.Contains(err.Error(), "greenhouse/acme") {
		t.Fatalf("fetch error %v", err)
	}
	if s.synced != nil {
		t.Fatal("a failed fetch must not reach the store (it would close every job)")
	}
	lever := acme
	lever.ATS = "lever"
	if _, err := newSyncer(&fakeConn{}, s).SyncCompany(context.Background(), lever, "manual"); err == nil {
		t.Fatal("unknown ATS accepted")
	}
	dbErr := errors.New("deadlock")
	if _, err := newSyncer(&fakeConn{}, &fakeStore{err: dbErr}).SyncCompany(context.Background(), acme, "manual"); !errors.Is(err, dbErr) {
		t.Fatalf("store error %v", err)
	}
}

// An empty board is a real answer (everything was taken down), unlike an error.
func TestEmptyBoardIsPassedOn(t *testing.T) {
	s := &fakeStore{}
	if _, err := newSyncer(&fakeConn{jobs: nil}, s).SyncCompany(context.Background(), acme, "schedule"); err != nil {
		t.Fatal(err)
	}
	if s.synced == nil || len(s.synced) != 0 {
		t.Fatalf("store got %v", s.synced)
	}
}

func TestRefreshJob(t *testing.T) {
	c := &fakeConn{one: &connector.Job{ExternalID: "ext-7", Title: "SWE II", Location: "NYC", DescriptionHTML: "<p>Rust</p>"}}
	s := &fakeStore{}
	sy := newSyncer(c, s)
	if _, err := sy.RefreshJob(context.Background(), 7); err != nil {
		t.Fatal(err)
	}
	if c.boards[0] != "acme/ext-7" || s.refreshID != 7 || s.refreshed == nil || s.refreshed.Text != "Rust" {
		t.Fatalf("refresh: boards %v id %d fetched %+v", c.boards, s.refreshID, s.refreshed)
	}

	// The ATS says the job is gone: the store is told so (it closes the job).
	c.one, c.err = nil, connector.ErrNotFound
	if _, err := sy.RefreshJob(context.Background(), 7); err != nil {
		t.Fatal(err)
	}
	if s.refreshed != nil || s.refreshes != 2 {
		t.Fatalf("gone job not applied: %+v", s.refreshed)
	}

	// Any other error is not a closure.
	c.err = errors.New("timeout")
	if _, err := sy.RefreshJob(context.Background(), 7); err == nil || s.refreshes != 2 {
		t.Fatalf("transient error treated as gone: %v", err)
	}
	if _, err := sy.RefreshJob(context.Background(), 404); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown job: %v", err)
	}
}
