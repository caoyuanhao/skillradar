package scheduler

import (
	"errors"
	"net"
	"sync"
	"time"
)

// IsNetworkError reports whether err means this machine could not reach the
// board at all (DNS lookup or connection failed), as opposed to the board
// answering badly. After a laptop wakes up every board fails this way at once.
func IsNetworkError(err error) bool {
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	var opErr *net.OpError
	return errors.As(err, &opErr) && opErr.Op == "dial"
}

// Breaker pauses dispatching while the network itself is down, so an outage
// is not booked as a failure of every company that happened to be due.
//
// Threshold network failures in a row (across companies; any answer from a
// board resets the count) open it. While open nothing is dispatched; after
// the pause one company goes out as a probe. A probe that reaches its board
// closes the breaker, one that fails the same way reopens it with the pause
// doubled up to MaxPause.
type Breaker struct {
	Threshold int
	MinPause  time.Duration
	MaxPause  time.Duration

	mu       sync.Mutex
	failures int
	open     bool
	until    time.Time
	pause    time.Duration
	probing  bool
	since    time.Time // when it opened
	held     int       // failures not booked against companies while open
}

func DefaultBreaker() *Breaker {
	return &Breaker{Threshold: 5, MinPause: 30 * time.Second, MaxPause: 5 * time.Minute}
}

// Permit says whether dispatching may happen now and, if so, whether only a
// single probe may go out.
func (b *Breaker) Permit(now time.Time) (ok, probe bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.open {
		return true, false
	}
	if b.probing || now.Before(b.until) {
		return false, false
	}
	b.probing = true
	return true, true
}

// Reached records a sync that got an answer from its board (success or any
// HTTP-level failure). It returns how long the network was down if this
// closed the breaker, else 0, and how many failures were held back.
func (b *Breaker) Reached(now time.Time) (down time.Duration, held int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures = 0
	if !b.open {
		return 0, 0
	}
	down, held = now.Sub(b.since), b.held
	b.open, b.probing, b.pause, b.held = false, false, 0, 0
	return max(down, time.Nanosecond), held
}

// Unreachable records a network failure. open says whether the breaker is
// open after it (the failure should then not count against the company);
// opened is true only for the failure that opened it.
func (b *Breaker) Unreachable(now time.Time) (open, opened bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures++
	switch {
	case b.open && b.probing: // probe failed: wait longer
		b.probing = false
		b.pause = min(2*b.pause, b.MaxPause)
		b.until = now.Add(b.pause)
	case b.open: // a sync that was already in flight
	case b.failures >= b.Threshold:
		b.open, opened = true, true
		b.since, b.pause = now, b.MinPause
		b.until = now.Add(b.pause)
	default:
		return false, false
	}
	b.held++
	return true, opened
}

// Down reports whether the breaker is open, and since when.
func (b *Breaker) Down() (since time.Time, down bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.open {
		return time.Time{}, false
	}
	return b.since, true
}

// Abandon releases a probe that ended without a verdict (shutdown, lock
// held elsewhere), so the next tick can send another.
func (b *Breaker) Abandon() {
	b.mu.Lock()
	b.probing = false
	b.mu.Unlock()
}
