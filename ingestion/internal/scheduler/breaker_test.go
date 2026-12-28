package scheduler

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"testing"
	"time"

	"skillradar/ingestion/internal/connector"
)

func TestIsNetworkError(t *testing.T) {
	dns := &url.Error{Op: "Get", URL: "https://api.ashbyhq.com/x", Err: &net.OpError{Op: "dial", Net: "tcp",
		Err: &net.DNSError{Err: "no such host", Name: "api.ashbyhq.com", IsNotFound: true}}}
	refused := &url.Error{Op: "Get", URL: "https://x", Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}}
	reset := &url.Error{Op: "Get", URL: "https://x", Err: &net.OpError{Op: "read", Net: "tcp", Err: errors.New("connection reset")}}
	for name, tc := range map[string]struct {
		err  error
		want bool
	}{
		"dns, wrapped like the syncer does":  {fmt.Errorf("list ashby/x: giving up after 4 attempts: %w", dns), true},
		"connection refused":                 {refused, true},
		"reset mid-response (board reached)": {reset, false},
		"404":                                {fmt.Errorf("list: %w", connector.ErrNotFound), false},
		"5xx":                                {&connector.StatusError{Code: 503, URL: "https://x"}, false},
	} {
		if got := IsNetworkError(tc.err); got != tc.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func testBreaker() *Breaker {
	return &Breaker{Threshold: 3, MinPause: time.Minute, MaxPause: 4 * time.Minute}
}

func TestBreakerOpensAfterThresholdInARow(t *testing.T) {
	b, now := testBreaker(), time.Now()
	for i := 1; i <= 2; i++ {
		if open, _ := b.Unreachable(now); open {
			t.Fatalf("open after %d failures", i)
		}
	}
	if ok, _ := b.Permit(now); !ok {
		t.Fatal("closed breaker must permit")
	}
	open, opened := b.Unreachable(now)
	if !open || !opened {
		t.Fatalf("third failure: open=%v opened=%v", open, opened)
	}
	if ok, _ := b.Permit(now.Add(59 * time.Second)); ok {
		t.Fatal("must pause")
	}
	// syncs that were already in flight are held back too, without reopening
	if open, opened := b.Unreachable(now); !open || opened {
		t.Fatalf("in-flight failure: open=%v opened=%v", open, opened)
	}
}

func TestAnswerFromABoardResetsTheCount(t *testing.T) {
	b, now := testBreaker(), time.Now()
	b.Unreachable(now)
	b.Unreachable(now)
	if down, _ := b.Reached(now); down != 0 {
		t.Fatal("closed breaker reported a recovery")
	}
	b.Unreachable(now)
	if open, _ := b.Unreachable(now); open {
		t.Fatal("count was not reset by the success in between")
	}
}

func TestProbeClosesOrBacksOff(t *testing.T) {
	b, t0 := testBreaker(), time.Now()
	for range 3 {
		b.Unreachable(t0)
	}
	// after the pause exactly one probe may go out
	at := t0.Add(time.Minute)
	if ok, probe := b.Permit(at); !ok || !probe {
		t.Fatalf("permit=%v probe=%v", ok, probe)
	}
	if ok, _ := b.Permit(at); ok {
		t.Fatal("second probe while the first is out")
	}
	// probe fails: pause doubles (1m -> 2m), then 4m, capped at 4m
	for _, pause := range []time.Duration{2 * time.Minute, 4 * time.Minute, 4 * time.Minute} {
		if open, opened := b.Unreachable(at); !open || opened {
			t.Fatal("failed probe must keep it open")
		}
		if ok, _ := b.Permit(at.Add(pause - time.Second)); ok {
			t.Fatalf("permitted before %s", pause)
		}
		at = at.Add(pause)
		if ok, probe := b.Permit(at); !ok || !probe {
			t.Fatalf("no probe after %s", pause)
		}
	}
	// probe reaches its board: closed, reports the outage
	down, held := b.Reached(at)
	if want := at.Sub(t0); down != want || held != 4 { // the failure that opened it + 3 failed probes
		t.Fatalf("down=%s held=%d, want %s and 4", down, held, want)
	}
	if ok, probe := b.Permit(at); !ok || probe {
		t.Fatal("must be fully closed")
	}
	// and the next outage starts again from the shortest pause
	for range 3 {
		b.Unreachable(at)
	}
	if ok, _ := b.Permit(at.Add(time.Minute)); !ok {
		t.Fatal("pause was not reset")
	}
}

func TestAbandonedProbeCanBeResent(t *testing.T) {
	b, now := testBreaker(), time.Now()
	for range 3 {
		b.Unreachable(now)
	}
	at := now.Add(time.Minute)
	b.Permit(at)
	b.Abandon() // e.g. nothing was due
	if ok, probe := b.Permit(at); !ok || !probe {
		t.Fatal("abandoned probe must free the slot")
	}
}

func TestDownSinceItOpened(t *testing.T) {
	b, now := testBreaker(), time.Now()
	if since, down := b.Down(); down || !since.IsZero() {
		t.Fatalf("new breaker: %v %v", since, down)
	}
	for range 3 {
		b.Unreachable(now)
	}
	// a failed probe an hour later does not restart the clock
	b.Permit(now.Add(time.Hour))
	b.Unreachable(now.Add(time.Hour))
	if since, down := b.Down(); !down || !since.Equal(now) {
		t.Errorf("open: since %v down %v, want %v", since, down, now)
	}
	b.Reached(now.Add(2 * time.Hour))
	if since, down := b.Down(); down || !since.IsZero() {
		t.Errorf("closed again: %v %v", since, down)
	}
}
