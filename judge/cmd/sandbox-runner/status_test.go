package main

import (
	"testing"

	"skillradar/judge/internal/protocol"
)

func TestStatus(t *testing.T) {
	const mem = 64 << 10 // KB
	cases := []struct {
		name string
		o    outcome
		want protocol.Status
	}{
		{"clean exit", outcome{cpuMillis: 10, cpuLimitMillis: 1000, maxRSSKB: 3000, memLimitKB: mem}, protocol.StatusOK},
		{"non-zero exit", outcome{crashed: true}, protocol.StatusRE},
		{"wall deadline", outcome{timedOut: true, crashed: true}, protocol.StatusTLE},
		{"cpu over limit", outcome{cpuMillis: 1001, cpuLimitMillis: 1000}, protocol.StatusTLE},
		{"cpu rlimit signal", outcome{sigxcpu: true, crashed: true}, protocol.StatusTLE},
		{"rss over limit", outcome{maxRSSKB: mem + 1, memLimitKB: mem, crashed: true}, protocol.StatusMLE},
		{"oom killed", outcome{oomKilled: true, crashed: true}, protocol.StatusMLE},
		{"no memory limit (java)", outcome{maxRSSKB: 900_000}, protocol.StatusOK},
		{"output flood wins", outcome{outputOverflow: true, timedOut: true, oomKilled: true}, protocol.StatusOLE},
		// Regression: a program far over its memory limit thrashed the page
		// cache, burned 6.7 s of CPU and was killed by SIGXCPU; it was judged
		// TLE although memory was the cause (seen under host load in CI-like runs).
		{"memory thrash hits the cpu limit", outcome{cpuMillis: 6761, cpuLimitMillis: 6000, sigxcpu: true,
			maxRSSKB: 445_248, memLimitKB: mem, crashed: true}, protocol.StatusMLE},
		{"slow but within memory", outcome{cpuMillis: 6761, cpuLimitMillis: 6000, sigxcpu: true,
			maxRSSKB: mem, memLimitKB: mem, crashed: true}, protocol.StatusTLE},
	}
	for _, c := range cases {
		if got := status(c.o); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
