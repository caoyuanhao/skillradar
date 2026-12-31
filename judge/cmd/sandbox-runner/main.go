//go:build linux

// Command sandbox-runner supervises untrusted code inside a sandbox
// container. It runs as PID 1, reads a protocol.Spec from stdin, writes the
// source and any files that go with it, compiles, runs every test and prints
// one protocol.Event per line on stdout.
//
// The container provides the outer walls (no network, read-only root, memory
// and pids cgroup limits, no capabilities, non-root user). The runner adds
// the per-test ones: rlimits on the child, a wall-clock deadline, an output
// cap, CPU and peak-memory accounting, OOM detection from the container's
// cgroup, and killing every leftover process between tests so nothing a test
// started can affect the next.
//
// `sandbox-runner exec <cpuSec> <fsize> <stack> <nofile> -- argv...` is the
// internal launcher: it applies rlimits to itself and execs the program, so
// limits are in place before any untrusted instruction runs.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"skillradar/judge/internal/protocol"
)

const (
	maxSpecBytes = 128 << 20
	stderrTail   = 8 << 10
	fileSizeCap  = 16 << 20
	openFiles    = 128
	childPath    = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "exec":
			launch(os.Args[2:])
			return
		case "version":
			fmt.Println("sandbox-runner", version)
			return
		}
	}
	out := json.NewEncoder(os.Stdout)
	if err := supervise(os.Stdin, out); err != nil {
		_ = out.Encode(protocol.Event{Kind: "error", Status: protocol.StatusSystem, Message: err.Error()})
		os.Exit(1)
	}
}

func supervise(in io.Reader, out *json.Encoder) error {
	var spec protocol.Spec
	if err := json.NewDecoder(io.LimitReader(in, maxSpecBytes)).Decode(&spec); err != nil {
		return fmt.Errorf("read spec: %w", err)
	}
	if len(spec.Run.Argv) == 0 {
		return errors.New("invalid spec")
	}
	if err := writeFile(spec.SourceFile, spec.Source); err != nil {
		return err
	}
	for name, text := range spec.Files {
		if err := writeFile(name, text); err != nil {
			return err
		}
	}

	if spec.Compile != nil {
		r := execute(*spec.Compile, nil, true)
		ev := r.event("compile", 0)
		if r.status != protocol.StatusOK {
			ev.Status = protocol.StatusFailed
			if r.status == protocol.StatusTLE {
				ev.Message = "compilation timed out"
			}
			if err := out.Encode(ev); err != nil {
				return err
			}
			return out.Encode(protocol.Event{Kind: "done"})
		}
		if err := out.Encode(ev); err != nil {
			return err
		}
	}

	for _, t := range spec.Tests {
		r := execute(spec.Run, []byte(t.Input), false)
		if err := out.Encode(r.event("test", t.ID)); err != nil {
			return err // the judge stopped reading (e.g. first failure): stop too
		}
	}
	return out.Encode(protocol.Event{Kind: "done"})
}

// writeFile puts a file directly under WorkDir.
func writeFile(name, text string) error {
	if name == "" || strings.ContainsAny(name, "/\\") {
		return fmt.Errorf("invalid file name %q", name)
	}
	if err := os.WriteFile(protocol.WorkDir+"/"+name, []byte(text), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

type result struct {
	status   protocol.Status
	exitCode int
	signal   string
	cpu      time.Duration
	wall     time.Duration
	maxRSSKB int64
	stdout   []byte
	stderr   []byte
}

func (r result) event(kind string, id int) protocol.Event {
	return protocol.Event{
		Kind: kind, TestID: id, Status: r.status, ExitCode: r.exitCode, Signal: r.signal,
		CPUMillis: r.cpu.Milliseconds(), WallMillis: r.wall.Milliseconds(), MemoryKB: r.maxRSSKB,
		Stdout: string(r.stdout), Stderr: string(r.stderr),
	}
}

// execute runs one command to completion (or until a limit stops it) and
// classifies the outcome. combine sends stdout to the stderr tail, which is
// what a compiler step wants.
func execute(c protocol.Command, input []byte, combine bool) result {
	oomBefore := oomKills()

	stdinR, stdinW, err := os.Pipe()
	if err != nil {
		return result{status: protocol.StatusSystem, stderr: []byte(err.Error())}
	}
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		return result{status: protocol.StatusSystem, stderr: []byte(err.Error())}
	}
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		return result{status: protocol.StatusSystem, stderr: []byte(err.Error())}
	}

	cpuSec := int64(0)
	if c.CPUMillis > 0 {
		cpuSec = (c.CPUMillis+999)/1000 + 1 // backstop; the precise check uses rusage
	}
	stack := c.MemoryKB * 1024
	if stack <= 0 || stack > 1<<30 {
		stack = 256 << 20
	}
	args := append([]string{"exec",
		strconv.FormatInt(cpuSec, 10), strconv.Itoa(fileSizeCap), strconv.FormatInt(stack, 10),
		strconv.Itoa(openFiles), "--"}, c.Argv...)
	cmd := exec.Command("/proc/self/exe", args...)
	cmd.Dir = protocol.WorkDir
	cmd.Env = []string{"PATH=" + childPath, "HOME=" + protocol.WorkDir, "TMPDIR=/tmp", "LANG=C.UTF-8"}
	cmd.Stdin = stdinR
	cmd.Stdout = stdoutW
	if combine {
		cmd.Stdout = stderrW
	}
	cmd.Stderr = stderrW
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	start := time.Now()
	if err := cmd.Start(); err != nil {
		for _, f := range []*os.File{stdinR, stdinW, stdoutR, stdoutW, stderrR, stderrW} {
			_ = f.Close()
		}
		return result{status: protocol.StatusSystem, stderr: []byte(err.Error())}
	}
	_ = stdinR.Close()
	_ = stdoutW.Close()
	_ = stderrW.Close()
	pgid := cmd.Process.Pid

	var timedOut, overflow atomic.Bool
	killGroup := func() { _ = syscall.Kill(-pgid, syscall.SIGKILL) }

	var wg sync.WaitGroup
	wg.Add(3)
	go func() { // stdin: the program may exit without reading it all
		defer wg.Done()
		_, _ = stdinW.Write(input)
		_ = stdinW.Close()
	}()
	var stdout []byte
	go func() {
		defer wg.Done()
		limit := c.OutputBytes
		if limit <= 0 {
			limit = 64 << 20
		}
		buf, err := io.ReadAll(io.LimitReader(stdoutR, limit+1))
		if err == nil && int64(len(buf)) > limit {
			overflow.Store(true)
			killGroup()
			buf = buf[:limit]
		}
		stdout = buf
		_ = stdoutR.Close()
	}()
	var stderr []byte
	go func() {
		defer wg.Done()
		stderr = readTail(stderrR, stderrTail)
		_ = stderrR.Close()
	}()

	wall := c.WallMillis
	if wall <= 0 {
		wall = 10_000
	}
	timer := time.AfterFunc(time.Duration(wall)*time.Millisecond, func() {
		timedOut.Store(true)
		killGroup()
	})
	state, waitErr := cmd.Process.Wait()
	elapsed := time.Since(start)
	timer.Stop()

	// Anything the program left behind (background children, processes that
	// left the group with setsid) dies now, before the next test.
	cleanup(pgid)
	wg.Wait()

	r := result{wall: elapsed, stdout: stdout, stderr: stderr}
	if waitErr != nil {
		r.status = protocol.StatusSystem
		r.stderr = []byte(waitErr.Error())
		return r
	}
	if ru, ok := state.SysUsage().(*syscall.Rusage); ok {
		r.cpu = time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
		r.maxRSSKB = ru.Maxrss
	}
	ws, _ := state.Sys().(syscall.WaitStatus)
	r.exitCode = state.ExitCode()
	if ws.Signaled() {
		r.signal = signalName(ws.Signal())
	}

	r.status = status(outcome{
		outputOverflow: overflow.Load(),
		timedOut:       timedOut.Load(),
		cpuMillis:      r.cpu.Milliseconds(),
		cpuLimitMillis: c.CPUMillis,
		sigxcpu:        ws.Signaled() && ws.Signal() == syscall.SIGXCPU,
		oomKilled:      oomKills() > oomBefore,
		maxRSSKB:       r.maxRSSKB,
		memLimitKB:     c.MemoryKB,
		crashed:        ws.Signaled() || r.exitCode != 0,
	})
	return r
}

// cleanup kills every process except the runner and reaps them. As PID 1 the
// runner may use kill(-1), which signals everything it is allowed to except
// itself; anywhere else (tests, debugging) it only touches the child's group.
func cleanup(pgid int) {
	_ = syscall.Kill(-pgid, syscall.SIGKILL)
	if os.Getpid() != 1 {
		return
	}
	_ = syscall.Kill(-1, syscall.SIGKILL)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var ws syscall.WaitStatus
		pid, err := syscall.Wait4(-1, &ws, syscall.WNOHANG, nil)
		if errors.Is(err, syscall.ECHILD) {
			return
		}
		if pid <= 0 {
			time.Sleep(2 * time.Millisecond)
		}
	}
}

// oomKills reads the container cgroup's OOM-kill counter (cgroup v2, private
// cgroup namespace: the container's own cgroup is the root).
func oomKills() int64 {
	data, err := os.ReadFile("/sys/fs/cgroup/memory.events")
	if err != nil {
		return 0
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "oom_kill "); ok {
			n, _ := strconv.ParseInt(v, 10, 64)
			return n
		}
	}
	return 0
}

// readTail keeps the last n bytes of r.
func readTail(r io.Reader, n int) []byte {
	buf := make([]byte, 0, n)
	chunk := make([]byte, 32<<10)
	for {
		k, err := r.Read(chunk)
		buf = append(buf, chunk[:k]...)
		if len(buf) > n {
			buf = append(buf[:0], buf[len(buf)-n:]...)
		}
		if err != nil {
			return buf
		}
	}
}

func signalName(s syscall.Signal) string {
	switch s {
	case syscall.SIGKILL:
		return "SIGKILL"
	case syscall.SIGSEGV:
		return "SIGSEGV"
	case syscall.SIGABRT:
		return "SIGABRT"
	case syscall.SIGFPE:
		return "SIGFPE"
	case syscall.SIGXCPU:
		return "SIGXCPU"
	case syscall.SIGXFSZ:
		return "SIGXFSZ"
	case syscall.SIGBUS:
		return "SIGBUS"
	case syscall.SIGPIPE:
		return "SIGPIPE"
	}
	return s.String()
}

// launch applies rlimits to the current process and replaces it with the
// program. Args: cpuSec fsize stack nofile -- argv...
func launch(args []string) {
	fail := func(msg string) {
		fmt.Fprintln(os.Stderr, "sandbox-runner:", msg)
		os.Exit(127)
	}
	if len(args) < 6 || args[4] != "--" {
		fail("usage: exec <cpuSec> <fsize> <stack> <nofile> -- argv...")
	}
	nums := make([]uint64, 4)
	for i := range nums {
		v, err := strconv.ParseUint(args[i], 10, 64)
		if err != nil {
			fail("bad limit " + args[i])
		}
		nums[i] = v
	}
	set := func(res int, cur, max uint64) {
		if err := syscall.Setrlimit(res, &syscall.Rlimit{Cur: cur, Max: max}); err != nil {
			fail(fmt.Sprintf("setrlimit %d: %v", res, err))
		}
	}
	if nums[0] > 0 {
		set(syscall.RLIMIT_CPU, nums[0], nums[0]+1)
	}
	set(syscall.RLIMIT_FSIZE, nums[1], nums[1])
	set(syscall.RLIMIT_STACK, nums[2], nums[2])
	set(syscall.RLIMIT_NOFILE, nums[3], nums[3])
	// 1, not 0: a kernel that pipes core dumps to a program, as WSL's does,
	// ignores the limit unless it is 1. WSL would write up to 1 GB to the host
	// for every program that crashes or runs out of CPU time.
	set(syscall.RLIMIT_CORE, 1, 1)

	argv := args[5:]
	path, err := exec.LookPath(argv[0])
	if err != nil {
		fail(err.Error())
	}
	if err := syscall.Exec(path, argv, os.Environ()); err != nil {
		fail(err.Error())
	}
}
