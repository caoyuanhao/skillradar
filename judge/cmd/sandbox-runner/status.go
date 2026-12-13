package main

import "skillradar/judge/internal/protocol"

// outcome is what the runner observed about one finished test.
type outcome struct {
	outputOverflow bool  // stdout passed the output cap
	timedOut       bool  // wall-clock deadline hit
	cpuMillis      int64 // user + system CPU
	cpuLimitMillis int64 // 0: none
	sigxcpu        bool  // killed by the CPU rlimit
	oomKilled      bool  // the cgroup OOM-killed something during the test
	maxRSSKB       int64
	memLimitKB     int64 // 0: none (e.g. Java, bounded by -Xmx instead)
	crashed        bool  // killed by a signal or non-zero exit
}

// status decides the test's status. Memory is checked before time: a
// program far over its memory limit makes the kernel reclaim pages
// constantly, which burns CPU and can hit the time limit too, and then the
// memory overrun is the cause. Output overflow comes first because the
// runner kills the program as soon as it happens.
func status(o outcome) protocol.Status {
	switch {
	case o.outputOverflow:
		return protocol.StatusOLE
	case o.oomKilled, o.memLimitKB > 0 && o.maxRSSKB > o.memLimitKB:
		return protocol.StatusMLE
	case o.timedOut, o.cpuLimitMillis > 0 && o.cpuMillis > o.cpuLimitMillis, o.sigxcpu:
		return protocol.StatusTLE
	case o.crashed:
		return protocol.StatusRE
	default:
		return protocol.StatusOK
	}
}
