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
	"fmt"
	"math"
	"strings"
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

	// Deactivations stay listed for this many days.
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
func Check(s State, now time.Time) []Alert {
	out := []Alert{}

	if s.Overdue >= MinOverdue && now.Sub(s.LastSuccess) >= StalledAfter {
		d := fmt.Sprintf("%d companies are waiting, but no sync has succeeded for %s.", s.Overdue, rough(now.Sub(s.LastSuccess)))
		if s.LastSuccess.IsZero() {
			d = fmt.Sprintf("%d companies are waiting and no sync has ever succeeded.", s.Overdue)
		}
		if s.NetworkDownSince.IsZero() {
			d += " The reason is in the ingestion container's log."
		} else {
			d += fmt.Sprintf(" This computer has not reached any job board for %s (DNS or connection failures).",
				rough(now.Sub(s.NetworkDownSince)))
		}
		out = append(out, Alert{Key: "collection", Title: "Collection has stopped", Detail: d})
	}

	for _, p := range s.Platforms {
		if p.Failing < max(MinFailing, int(math.Ceil(FailingShare*float64(p.Active)))) {
			continue
		}
		name := strings.ToUpper(p.ATS[:1]) + p.ATS[1:]
		out = append(out, Alert{Key: "platform:" + p.ATS, Title: name + " syncs keep failing",
			Detail: fmt.Sprintf("%d of %d companies have failed %d or more times in a row. Latest error: %s",
				p.Failing, p.Active, FailingAfter, p.LastError)})
	}

	if s.Unextracted >= MinUnextracted {
		out = append(out, Alert{Key: "extraction", Title: "Skill extraction is behind",
			Detail: fmt.Sprintf("%d posting versions have waited more than %s for it, so trends are missing them."+
				" The reason is in the skill-extractor container's log.", s.Unextracted, rough(ExtractWithin))})
	}

	if s.WorkedSinceBuild >= BuildWithin {
		last := "They were never built"
		if !s.LastBuild.IsZero() {
			last = "The last build was " + rough(now.Sub(s.LastBuild)) + " ago"
		}
		out = append(out, Alert{Key: "trends", Title: "Trends are out of date",
			Detail: last + "; one is due every 6 hours while the stack is up. The reason is in the trends-builder container's log."})
	}

	for _, d := range s.Deactivated {
		what, whose := fmt.Sprintf("%d companies", len(d.Names)), "Their job boards are"
		if len(d.Names) == 1 {
			what, whose = "1 company", "Its job board is"
		}
		out = append(out, Alert{Key: "deactivated:" + d.Day.Format(time.DateOnly), Once: true,
			Title: what + " deactivated on " + d.Day.Format("2 January"),
			Detail: whose + " gone (404), so syncing stopped and the open jobs were closed: " +
				list(d.Names) + "."})
	}
	return out
}

// list joins names, cut to maxNames.
func list(names []string) string {
	if len(names) <= maxNames {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:maxNames], ", "), len(names)-maxNames)
}

// rough renders a duration the way a person would say it.
func rough(d time.Duration) string {
	switch {
	case d < 2*time.Hour:
		return fmt.Sprintf("%d minutes", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	default:
		return fmt.Sprintf("%d days", int(d.Hours()/24))
	}
}
