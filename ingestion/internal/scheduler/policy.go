package scheduler

import (
	"errors"
	"math/rand/v2"
	"time"

	"skillradar/ingestion/internal/connector"
)

// DeactivateAfterNotFound: a board that answers 404 this many syncs in a row
// is considered gone (company left the ATS or renamed its board).
const DeactivateAfterNotFound = 5

// ShouldDeactivate only reacts to "not found"; network errors, 5xx and
// timeouts never deactivate a company, however often they repeat.
func ShouldDeactivate(err error, consecutiveFailures int) bool {
	return errors.Is(err, connector.ErrNotFound) && consecutiveFailures >= DeactivateAfterNotFound
}

// Policy decides when a company is synced next. Pure functions; no I/O.
type Policy struct {
	Intervals   map[string]time.Duration // by tier: hot / normal / cold
	Jitter      float64                  // ±fraction applied to intervals, e.g. 0.1
	BaseBackoff time.Duration            // first retry delay after a failure
	ColdAfter   time.Duration            // no changes for this long -> cold
	rand        func() float64
}

func DefaultPolicy() Policy {
	return Policy{
		Intervals:   map[string]time.Duration{"hot": 2 * time.Hour, "normal": 24 * time.Hour, "cold": 72 * time.Hour},
		Jitter:      0.1,
		BaseBackoff: 5 * time.Minute,
		ColdAfter:   30 * 24 * time.Hour,
	}
}

func (p Policy) interval(tier string) time.Duration {
	if d, ok := p.Intervals[tier]; ok {
		return d
	}
	return p.Intervals["normal"]
}

func (p Policy) jitter(d time.Duration) time.Duration {
	r := rand.Float64
	if p.rand != nil {
		r = p.rand
	}
	f := 1 + p.Jitter*(2*r()-1) // [1-J, 1+J]
	return time.Duration(float64(d) * f)
}

// NextAfterSuccess returns the next sync time and the (possibly new) tier.
// "hot" is owned by user interest (watchlists) and never changed here;
// normal <-> cold follows how often the board actually changes.
func (p Policy) NextAfterSuccess(now time.Time, tier string, changed bool, lastChange, created time.Time) (time.Time, string) {
	newTier := tier
	switch {
	case tier == "cold" && changed:
		newTier = "normal"
	case tier == "normal" && !changed:
		ref := lastChange
		if ref.IsZero() {
			ref = created
		}
		if now.Sub(ref) >= p.ColdAfter {
			newTier = "cold"
		}
	}
	return now.Add(p.jitter(p.interval(newTier))), newTier
}

// NextAfterFailure backs off exponentially (base * 2^(n-1)), capped at the
// tier's normal interval so a flaky board is never checked less often than
// a healthy one.
func (p Policy) NextAfterFailure(now time.Time, tier string, failures int) time.Time {
	if failures < 1 {
		failures = 1
	}
	limit := p.interval(tier)
	d := p.BaseBackoff
	for i := 1; i < failures && d < limit; i++ {
		d *= 2
	}
	return now.Add(p.jitter(min(d, limit)))
}
