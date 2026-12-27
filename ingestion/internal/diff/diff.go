// Package diff compares what the database knows about a company's jobs with
// what the ATS returned just now, and produces a Plan. It is a pure function
// so every edge case is unit-testable without a database.
package diff

import (
	"fmt"
	"time"

	"skillradar/ingestion/internal/connector"
)

const (
	StatusOpen   = "OPEN"
	StatusClosed = "CLOSED"
)

// Existing is the stored state of one job.
type Existing struct {
	JobID       int64
	ExternalID  string
	Status      string
	ContentHash string
	MissCount   int
	Version     int
	LastSeenAt  time.Time // last time a listing contained the job
}

// Fetched is one job from the ATS after normalization.
type Fetched struct {
	connector.Job
	Text string // plain-text description
	Hash string // normalize.ContentHash(title, location, text)
}

// Change pairs a stored job with its freshly fetched state.
type Change struct {
	Existing       Existing
	Fetched        Fetched
	ContentChanged bool
}

// Plan lists what to do; every Existing job appears in at most one bucket.
type Plan struct {
	Create []Fetched // new external IDs
	Update []Change  // open, content changed        -> new version, job.updated
	Seen   []Change  // open, content unchanged     -> refresh metadata, reset misses
	Reopen []Change  // closed job is listed again  -> job.reopened (+ version if changed)
	Miss   []Existing
	Close  []Existing // open, missing CloseAfter times in a row -> job.closed

	// Anomaly is set when the listing looks broken (e.g. empty while many jobs
	// are open). Misses are then suppressed so one bad response cannot close
	// a whole company's postings.
	Anomaly string
}

// Options tune the diff.
type Options struct {
	// CloseAfter: consecutive syncs a job must be missing before it is closed.
	CloseAfter int
	// EmptyGuard: an empty listing is an anomaly when at least this many jobs
	// are currently open. 0 disables the guard.
	EmptyGuard int
	// GuardExpiry: the guard stops protecting a company none of whose open
	// jobs was listed for this long. A board that is empty for a week has
	// moved off the ATS (or really has no openings), not hiccupped; without
	// the expiry its jobs stayed open forever. 0 never expires.
	GuardExpiry time.Duration
	// Now is the sync time, for GuardExpiry.
	Now time.Time
}

func DefaultOptions() Options {
	return Options{CloseAfter: 3, EmptyGuard: 3, GuardExpiry: 7 * 24 * time.Hour}
}

// Changed reports whether the plan alters anything readers care about.
func (p Plan) Changed() bool {
	return len(p.Create)+len(p.Update)+len(p.Reopen)+len(p.Close) > 0
}

// Compute builds the plan. fetched may contain duplicate IDs; the first wins.
func Compute(existing []Existing, fetched []Fetched, opt Options) Plan {
	if opt.CloseAfter < 1 {
		opt.CloseAfter = 1
	}

	byID := make(map[string]Existing, len(existing))
	open := 0
	var newest time.Time // last time any open job was listed
	for _, e := range existing {
		byID[e.ExternalID] = e
		if e.Status == StatusOpen {
			open++
			if e.LastSeenAt.After(newest) {
				newest = e.LastSeenAt
			}
		}
	}

	var p Plan
	seen := make(map[string]bool, len(fetched))
	for _, f := range fetched {
		if f.ExternalID == "" || seen[f.ExternalID] {
			continue
		}
		seen[f.ExternalID] = true

		e, ok := byID[f.ExternalID]
		switch {
		case !ok:
			p.Create = append(p.Create, f)
		case e.Status == StatusClosed:
			p.Reopen = append(p.Reopen, Change{Existing: e, Fetched: f, ContentChanged: e.ContentHash != f.Hash})
		case e.ContentHash != f.Hash:
			p.Update = append(p.Update, Change{Existing: e, Fetched: f, ContentChanged: true})
		default:
			p.Seen = append(p.Seen, Change{Existing: e, Fetched: f})
		}
	}

	expired := opt.GuardExpiry > 0 && !opt.Now.IsZero() && opt.Now.Sub(newest) >= opt.GuardExpiry
	if len(seen) == 0 && opt.EmptyGuard > 0 && open >= opt.EmptyGuard && !expired {
		p.Anomaly = fmt.Sprintf("listing returned 0 jobs while %d are open; misses suppressed", open)
		return p
	}

	for _, e := range existing {
		if e.Status != StatusOpen || seen[e.ExternalID] {
			continue
		}
		if e.MissCount+1 >= opt.CloseAfter {
			p.Close = append(p.Close, e)
		} else {
			p.Miss = append(p.Miss, e)
		}
	}
	return p
}
