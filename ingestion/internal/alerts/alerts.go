// Package alerts decides which states of the pipeline a person should hear
// about. It is pure: store.PipelineState reads the State, GET /v1/alerts
// serves the result, and scripts/watchdog.ps1 shows it on the desktop.
//
// The collector runs on a laptop that sleeps and whose Docker is often off,
// so no rule fires on wall-clock age alone. Right after a wake-up collection
// does look stopped for a moment; the watchdog shows a problem only when two
// checks in a row report it.
package alerts

import (
	"math"
	"time"
)

const (
	// Collection has stopped when companies wait past their due time and no
	// sync of any company succeeds. Either alone is normal: at quiet hours
	// nothing is due, and after a night's sleep everything is overdue.
	OverdueAfter = time.Hour
	MinOverdue   = 10
	StalledAfter = time.Hour

	// A platform (Greenhouse, Lever, Ashby) is in trouble when many of its
	// companies keep failing: its API changed or it blocks us. Single boards
	// come and go; in the first seven weeks no platform had more than 5
	// failing companies at a time.
	FailingAfter = 3 // failures in a row
	MinFailing   = 20
	FailingShare = 0.05

	// Versions are extracted within seconds, or by the hourly backfill.
	ExtractWithin  = 3 * time.Hour
	MinUnextracted = 10

	// Trends are built every 6 hours that the stack is up; the longest gap
	// in the first seven weeks was 6.7 hours of collecting.
	BuildWithin = 9 * time.Hour

	// Deactivations stay listed for this many days, each with up to maxNames names.
	DeactivatedDays = 7
	maxNames        = 8
)

// State is what the rules look at.
type State struct {
	LastSuccess      time.Time // newest successful sync of any company; zero if none
	Overdue          int       // active companies due more than OverdueAfter ago
	NetworkDownSince time.Time // set while the scheduler has paused because nothing is reachable
	Platforms        []Platform
	Unextracted      int       // posting versions older than ExtractWithin without skills
	LastBuild        time.Time // newest trends build; zero if none
	// WorkedSinceBuild is how long the collector has been at work since that
	// build. The builder only runs then, so the build's age says little.
	WorkedSinceBuild time.Duration
	Deactivated      []DeactivatedDay
}

type Platform struct {
	ATS       string
	Active    int
	Failing   int // active companies with FailingAfter failures in a row
	LastError string
}

// DeactivatedDay is the companies given up on during one UTC day.
type DeactivatedDay struct {
	Day   time.Time
	Names []string
}

// Alert is one thing to tell a person.
type Alert struct {
	Key    string `json:"key"` // stays the same for as long as the problem lasts
	Title  string `json:"title"`
	Detail string `json:"detail"`
	// Once marks news rather than a state: worth telling once, not repeating.
	Once bool `json:"once"`
}

// Check returns what is wrong now, most urgent first; empty when all is well.
// The texts are Chinese if lang is "zh", otherwise English.
func Check(s State, now time.Time, lang string) []Alert {
	out, w := []Alert{}, in(lang)
	add := func(key string, a Alert) {
		a.Key = key
		out = append(out, a)
	}
	if s.Overdue >= MinOverdue && now.Sub(s.LastSuccess) >= StalledAfter {
		add("collection", w.collection(s, now))
	}
	for _, p := range s.Platforms {
		if p.Failing >= max(MinFailing, int(math.Ceil(FailingShare*float64(p.Active)))) {
			add("platform:"+p.ATS, w.platform(p))
		}
	}
	if s.Unextracted >= MinUnextracted {
		add("extraction", w.extraction(s))
	}
	if s.WorkedSinceBuild >= BuildWithin {
		add("trends", w.trends(s, now))
	}
	for _, d := range s.Deactivated {
		a := w.deactivated(d)
		a.Once = true
		add("deactivated:"+d.Day.Format(time.DateOnly), a)
	}
	return out
}
