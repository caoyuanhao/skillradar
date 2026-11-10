package scheduler

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"skillradar/ingestion/internal/connector"
)

func fixedPolicy() Policy {
	p := DefaultPolicy()
	p.rand = func() float64 { return 0.5 } // jitter factor exactly 1
	return p
}

func TestNextAfterSuccessIntervals(t *testing.T) {
	p := fixedPolicy()
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	recent := now.Add(-time.Hour)
	for tier, want := range map[string]time.Duration{"hot": 2 * time.Hour, "normal": 24 * time.Hour, "cold": 72 * time.Hour} {
		next, newTier := p.NextAfterSuccess(now, tier, false, recent, recent)
		if tier == "cold" {
			// cold stays cold without changes
			if newTier != "cold" {
				t.Errorf("cold -> %s", newTier)
			}
		}
		if got := next.Sub(now); got != want {
			t.Errorf("%s: interval %v, want %v", tier, got, want)
		}
	}
}

func TestTierTransitions(t *testing.T) {
	p := fixedPolicy()
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	old := now.Add(-31 * 24 * time.Hour)
	recent := now.Add(-24 * time.Hour)

	cases := []struct {
		tier       string
		changed    bool
		lastChange time.Time
		created    time.Time
		want       string
	}{
		{"normal", false, old, old, "cold"},         // quiet for > 30 days
		{"normal", false, recent, old, "normal"},    // changed recently
		{"normal", false, time.Time{}, old, "cold"}, // never changed, created long ago
		{"normal", false, time.Time{}, recent, "normal"},
		{"cold", true, old, old, "normal"}, // came back to life
		{"cold", false, old, old, "cold"},
		{"hot", false, old, old, "hot"}, // hot is owned by user interest
	}
	for _, c := range cases {
		if _, got := p.NextAfterSuccess(now, c.tier, c.changed, c.lastChange, c.created); got != c.want {
			t.Errorf("%+v: got %s", c, got)
		}
	}
}

func TestBackoff(t *testing.T) {
	p := fixedPolicy()
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	want := []time.Duration{5 * time.Minute, 10 * time.Minute, 20 * time.Minute, 40 * time.Minute, 80 * time.Minute, 2 * time.Hour, 2 * time.Hour}
	for i, w := range want {
		if got := p.NextAfterFailure(now, "hot", i+1).Sub(now); got != w {
			t.Errorf("hot failure %d: %v, want %v", i+1, got, w)
		}
	}
	if got := p.NextAfterFailure(now, "normal", 50).Sub(now); got != 24*time.Hour {
		t.Errorf("normal cap: %v", got)
	}
}

func TestShouldDeactivate(t *testing.T) {
	notFound := fmt.Errorf("list lever/x: %w", connector.ErrNotFound)
	if ShouldDeactivate(notFound, DeactivateAfterNotFound-1) {
		t.Error("deactivated too early")
	}
	if !ShouldDeactivate(notFound, DeactivateAfterNotFound) {
		t.Error("not deactivated after repeated 404s")
	}
	if ShouldDeactivate(errors.New("connection reset"), 100) {
		t.Error("network errors must never deactivate")
	}
	if ShouldDeactivate(&connector.StatusError{Code: 503}, 100) {
		t.Error("5xx must never deactivate")
	}
}

func TestJitterBounds(t *testing.T) {
	p := DefaultPolicy()
	now := time.Now()
	for range 1000 {
		next, _ := p.NextAfterSuccess(now, "hot", true, now, now)
		d := next.Sub(now)
		if d < 108*time.Minute || d > 132*time.Minute {
			t.Fatalf("jittered interval %v outside ±10%% of 2h", d)
		}
	}
}
