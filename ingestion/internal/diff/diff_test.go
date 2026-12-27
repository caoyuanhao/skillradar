package diff

import (
	"slices"
	"testing"
	"time"

	"skillradar/ingestion/internal/connector"
)

func open(id string, hash string, misses int) Existing {
	return Existing{JobID: int64(len(id)), ExternalID: id, Status: StatusOpen, ContentHash: hash, MissCount: misses, Version: 1}
}

func closed(id, hash string) Existing {
	return Existing{ExternalID: id, Status: StatusClosed, ContentHash: hash, Version: 1}
}

func fetched(id, hash string) Fetched {
	return Fetched{Job: connector.Job{ExternalID: id}, Hash: hash}
}

func ids[T any](xs []T, id func(T) string) []string {
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		out = append(out, id(x))
	}
	slices.Sort(out)
	return out
}

func fid(f Fetched) string  { return f.ExternalID }
func cid(c Change) string   { return c.Existing.ExternalID }
func eid(e Existing) string { return e.ExternalID }

type want struct {
	create, update, seen, reopen, miss, close []string
	anomaly                                   bool
}

func check(t *testing.T, p Plan, w want) {
	t.Helper()
	eq := func(name string, got, want []string) {
		if want == nil {
			want = []string{}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	eq("create", ids(p.Create, fid), w.create)
	eq("update", ids(p.Update, cid), w.update)
	eq("seen", ids(p.Seen, cid), w.seen)
	eq("reopen", ids(p.Reopen, cid), w.reopen)
	eq("miss", ids(p.Miss, eid), w.miss)
	eq("close", ids(p.Close, eid), w.close)
	if (p.Anomaly != "") != w.anomaly {
		t.Errorf("anomaly = %q, want %v", p.Anomaly, w.anomaly)
	}
}

func TestCompute(t *testing.T) {
	opt := DefaultOptions() // CloseAfter 3, EmptyGuard 3

	cases := []struct {
		name     string
		existing []Existing
		fetched  []Fetched
		want     want
	}{
		{
			name:    "first sync creates everything",
			fetched: []Fetched{fetched("a", "h1"), fetched("b", "h2")},
			want:    want{create: []string{"a", "b"}},
		},
		{
			name:     "unchanged job is seen",
			existing: []Existing{open("a", "h1", 0)},
			fetched:  []Fetched{fetched("a", "h1")},
			want:     want{seen: []string{"a"}},
		},
		{
			name:     "content change is an update",
			existing: []Existing{open("a", "h1", 0)},
			fetched:  []Fetched{fetched("a", "h1-edited")},
			want:     want{update: []string{"a"}},
		},
		{
			name:     "missing job accumulates misses before closing",
			existing: []Existing{open("a", "h1", 0), open("b", "h2", 1), open("c", "h3", 2)},
			fetched:  []Fetched{fetched("x", "hx")},
			want:     want{create: []string{"x"}, miss: []string{"a", "b"}, close: []string{"c"}},
		},
		{
			name:     "reappearing job resets misses via seen",
			existing: []Existing{open("a", "h1", 2)},
			fetched:  []Fetched{fetched("a", "h1")},
			want:     want{seen: []string{"a"}},
		},
		{
			name:     "closed job listed again is reopened",
			existing: []Existing{closed("a", "h1"), closed("b", "h2")},
			fetched:  []Fetched{fetched("a", "h1"), fetched("b", "h2-new")},
			want:     want{reopen: []string{"a", "b"}},
		},
		{
			name:     "closed job still missing is left alone",
			existing: []Existing{closed("a", "h1"), open("b", "h2", 0)},
			fetched:  []Fetched{fetched("b", "h2")},
			want:     want{seen: []string{"b"}},
		},
		{
			name:     "empty listing with many open jobs is an anomaly",
			existing: []Existing{open("a", "h", 2), open("b", "h", 2), open("c", "h", 2)},
			fetched:  nil,
			want:     want{anomaly: true},
		},
		{
			name:     "empty listing with few open jobs closes normally",
			existing: []Existing{open("a", "h", 2), open("b", "h", 0)},
			fetched:  nil,
			want:     want{close: []string{"a"}, miss: []string{"b"}},
		},
		{
			name:     "duplicate and empty IDs in the feed are ignored",
			existing: []Existing{open("a", "h1", 0)},
			fetched:  []Fetched{fetched("a", "h1"), fetched("a", "other"), fetched("", "h")},
			want:     want{seen: []string{"a"}},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			check(t, Compute(c.existing, c.fetched, opt), c.want)
		})
	}
}

func TestReopenFlagsContentChange(t *testing.T) {
	p := Compute([]Existing{closed("a", "h1"), closed("b", "h2")},
		[]Fetched{fetched("a", "h1"), fetched("b", "h2-new")}, DefaultOptions())
	got := map[string]bool{}
	for _, r := range p.Reopen {
		got[r.Existing.ExternalID] = r.ContentChanged
	}
	if got["a"] || !got["b"] {
		t.Errorf("ContentChanged = %v", got)
	}
}

func TestCloseAfterOne(t *testing.T) {
	p := Compute([]Existing{open("a", "h", 0)}, []Fetched{fetched("b", "h")}, Options{CloseAfter: 1})
	check(t, p, want{create: []string{"b"}, close: []string{"a"}})
}

func TestChanged(t *testing.T) {
	if (Plan{Seen: []Change{{}}, Miss: []Existing{{}}}).Changed() {
		t.Error("seen/miss only should not count as a change")
	}
	if !(Plan{Close: []Existing{{}}}).Changed() {
		t.Error("close should count as a change")
	}
}

func TestEmptyGuardExpires(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	opt := DefaultOptions()
	opt.Now = now
	lastSeen := func(e Existing, ago time.Duration) Existing { e.LastSeenAt = now.Add(-ago); return e }

	// listed two days ago: an empty response is a hiccup
	recent := []Existing{lastSeen(open("a", "h", 0), 48*time.Hour), lastSeen(open("b", "h", 0), 9*24*time.Hour),
		lastSeen(open("c", "h", 2), 9*24*time.Hour)}
	if p := Compute(recent, nil, opt); p.Anomaly == "" || len(p.Miss)+len(p.Close) != 0 {
		t.Fatalf("guard should hold: %+v", p)
	}
	// none listed for over a week: the board really is empty, misses count again
	stale := []Existing{lastSeen(open("a", "h", 0), 8*24*time.Hour), lastSeen(open("b", "h", 0), 9*24*time.Hour),
		lastSeen(open("c", "h", 2), 9*24*time.Hour)}
	p := Compute(stale, nil, opt)
	if p.Anomaly != "" || len(p.Miss) != 2 || len(p.Close) != 1 || p.Close[0].ExternalID != "c" {
		t.Fatalf("guard should have expired: %+v", p)
	}
	// without Now (or with GuardExpiry 0) the guard never expires
	opt.Now = time.Time{}
	if p := Compute(stale, nil, opt); p.Anomaly == "" {
		t.Fatalf("guard without Now: %+v", p)
	}
}
