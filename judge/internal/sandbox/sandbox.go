// Package sandbox judges one submission: it starts a disposable, locked-down
// container from the sandbox image, streams the program and test inputs to
// sandbox-runner inside it, compares each output with the expected one
// outside the container, and turns the result into verdicts.
package sandbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"skillradar/judge/internal/checker"
	"skillradar/judge/internal/docker"
	"skillradar/judge/internal/protocol"
)

// Verdict is the outcome of a test or a whole submission.
type Verdict string

const (
	AC  Verdict = "AC" // accepted
	WA  Verdict = "WA" // wrong answer
	TLE Verdict = "TLE"
	MLE Verdict = "MLE"
	OLE Verdict = "OLE" // output limit exceeded
	RE  Verdict = "RE"  // runtime error
	CE  Verdict = "CE"  // compilation error
	SE  Verdict = "SE"  // system error: the judge failed, not the program
)

// Request limits.
const (
	MaxSourceBytes     = 64 << 10
	MaxTests           = 200
	MaxTestDataBytes   = 32 << 20
	MaxUnitTestBytes   = 256 << 10
	DefaultTimeMillis  = 1000
	MinTimeMillis      = 100
	MaxTimeMillis      = 10_000
	DefaultMemoryMB    = 256
	MinMemoryMB        = 16
	MaxMemoryMB        = 1024
	outputPreviewBytes = 1 << 10
	stderrPreviewBytes = 2 << 10
)

// maxOverLimit is how many tests may run out of time or memory before RunAll
// gives up on the rest: an endless loop would otherwise hold a worker for the
// full time limit of every test.
const maxOverLimit = 3

// TestCase is one input and its expected output.
type TestCase struct {
	Input    string `json:"input"`
	Expected string `json:"expected"`
}

// Request is one submission to judge.
type Request struct {
	Language string     `json:"language"`
	Source   string     `json:"source"`
	Tests    []TestCase `json:"tests"`
	// TimeLimitMillis is the CPU-time limit for C++; see Language.TimeFactor.
	TimeLimitMillis int64        `json:"timeLimitMillis,omitempty"`
	MemoryLimitMB   int64        `json:"memoryLimitMB,omitempty"`
	Checker         checker.Spec `json:"checker"`
	// UnitTests is a test file that judges Source, which is then a module with
	// a function or a class instead of a program. Each test's input names one
	// test of the file (Python: "Class.test_method") and has no expected
	// output; Checker is not used. The file runs next to the submission, which
	// could read it: fine for practice, not for ranking people.
	UnitTests string `json:"unitTests,omitempty"`
	// RunAll keeps going after the first failing test (default: stop), until
	// maxOverLimit tests ran out of time or memory.
	RunAll bool `json:"runAll,omitempty"`
}

// Validate checks the request and fills defaults.
func (r *Request) Validate() error {
	lang, ok := Languages[r.Language]
	if !ok {
		return fmt.Errorf("unsupported language %q", r.Language)
	}
	if strings.TrimSpace(r.Source) == "" {
		return errors.New("source is empty")
	}
	if len(r.Source) > MaxSourceBytes {
		return fmt.Errorf("source is larger than %d bytes", MaxSourceBytes)
	}
	if len(r.Tests) == 0 || len(r.Tests) > MaxTests {
		return fmt.Errorf("between 1 and %d tests are required", MaxTests)
	}
	total := 0
	for _, t := range r.Tests {
		total += len(t.Input) + len(t.Expected)
	}
	if total > MaxTestDataBytes {
		return fmt.Errorf("test data is larger than %d bytes", MaxTestDataBytes)
	}
	if r.UnitTests != "" {
		if lang.UnitTests == nil {
			return fmt.Errorf("unit tests are not supported in %s", lang.Name)
		}
		if len(r.UnitTests) > MaxUnitTestBytes {
			return fmt.Errorf("the unit test file is larger than %d bytes", MaxUnitTestBytes)
		}
		for _, t := range r.Tests {
			if strings.TrimSpace(t.Input) == "" || t.Expected != "" {
				return errors.New("a unit test has its name as input and no expected output")
			}
		}
	}
	if r.TimeLimitMillis == 0 {
		r.TimeLimitMillis = DefaultTimeMillis
	}
	if r.TimeLimitMillis < MinTimeMillis || r.TimeLimitMillis > MaxTimeMillis {
		return fmt.Errorf("time limit must be %d–%d ms", MinTimeMillis, MaxTimeMillis)
	}
	if r.MemoryLimitMB == 0 {
		r.MemoryLimitMB = DefaultMemoryMB
	}
	if r.MemoryLimitMB < MinMemoryMB || r.MemoryLimitMB > MaxMemoryMB {
		return fmt.Errorf("memory limit must be %d–%d MB", MinMemoryMB, MaxMemoryMB)
	}
	return r.Checker.Validate()
}

// TestResult is the outcome of one test.
type TestResult struct {
	ID         int     `json:"id"`
	Verdict    Verdict `json:"verdict"`
	TimeMillis int64   `json:"timeMillis"` // CPU time
	WallMillis int64   `json:"wallMillis"`
	MemoryKB   int64   `json:"memoryKB"` // peak resident size
	ExitCode   int     `json:"exitCode"`
	Signal     string  `json:"signal,omitempty"`
	Reason     string  `json:"reason,omitempty"`
	// Output and Stderr are previews; callers decide whether a user may see
	// them (e.g. only for sample tests).
	Output string `json:"output,omitempty"`
	Stderr string `json:"stderr,omitempty"`
}

// Result is the outcome of a submission.
type Result struct {
	Verdict       Verdict      `json:"verdict"`
	Language      string       `json:"language"`
	CompileOutput string       `json:"compileOutput,omitempty"`
	Tests         []TestResult `json:"tests"`
	Passed        int          `json:"passed"`
	Total         int          `json:"total"`
	TimeMillis    int64        `json:"timeMillis"` // max over tests
	MemoryKB      int64        `json:"memoryKB"`   // max over tests
	// Limits actually applied, after the language's time factor.
	TimeLimitMillis int64  `json:"timeLimitMillis"`
	MemoryLimitMB   int64  `json:"memoryLimitMB"`
	Message         string `json:"message,omitempty"` // for SE
	JudgeMillis     int64  `json:"judgeMillis"`
}

// Config tunes the sandbox.
type Config struct {
	Image     string  // sandbox image, e.g. skillradar/judge-sandbox:2
	Workers   int     // concurrent containers
	PidsLimit int64   // processes and threads per container
	CPUs      float64 // CPU share per container
	BoxMB     int64   // writable tmpfs for source and binaries
}

// Label marks every container the judge creates, so leftovers from a crash
// can be found and removed at startup.
const Label = "skillradar.judge=sandbox"

// Judge runs submissions, at most Config.Workers at a time.
type Judge struct {
	docker *docker.Client
	cfg    Config
	slots  chan struct{}
	log    *slog.Logger
}

// New returns a judge. Call Prepare before the first Run.
func New(cli *docker.Client, cfg Config, log *slog.Logger) *Judge {
	if cfg.Workers <= 0 {
		cfg.Workers = 2
	}
	if cfg.PidsLimit <= 0 {
		cfg.PidsLimit = 64
	}
	if cfg.CPUs <= 0 {
		cfg.CPUs = 1
	}
	if cfg.BoxMB <= 0 {
		cfg.BoxMB = 64
	}
	return &Judge{docker: cli, cfg: cfg, slots: make(chan struct{}, cfg.Workers), log: log}
}

// Prepare checks the daemon and image and removes containers left over from
// a previous run of the judge.
func (j *Judge) Prepare(ctx context.Context) error {
	if err := j.Ready(ctx); err != nil {
		return err
	}
	ids, err := j.docker.ListByLabel(ctx, Label)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := j.docker.Remove(ctx, id); err != nil {
			j.log.Warn("remove leftover sandbox", "id", id, "err", err)
		}
	}
	if len(ids) > 0 {
		j.log.Info("removed leftover sandboxes", "count", len(ids))
	}
	return nil
}

// Ready reports whether submissions can run now.
func (j *Judge) Ready(ctx context.Context) error {
	if err := j.docker.Ping(ctx); err != nil {
		return fmt.Errorf("docker: %w", err)
	}
	ok, err := j.docker.ImageExists(ctx, j.cfg.Image)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("sandbox image %s is missing", j.cfg.Image)
	}
	return nil
}

// Run judges one submission. The error is non-nil only when the request is
// invalid or ctx ends while waiting for a worker; failures of the judge
// itself are reported as an SE verdict.
func (j *Judge) Run(ctx context.Context, req Request) (Result, error) {
	if err := req.Validate(); err != nil {
		return Result{}, err
	}
	select {
	case j.slots <- struct{}{}:
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
	defer func() { <-j.slots }()

	start := time.Now()
	res := j.run(ctx, req)
	res.JudgeMillis = time.Since(start).Milliseconds()
	j.log.Info("judged", "language", req.Language, "verdict", res.Verdict, "passed", res.Passed,
		"total", res.Total, "ms", res.JudgeMillis)
	return res, nil
}

func (j *Judge) run(ctx context.Context, req Request) Result {
	lang := Languages[req.Language]
	timeMs := int64(float64(req.TimeLimitMillis)*lang.TimeFactor) + lang.TimeExtraMillis
	run := protocol.Command{
		Argv:        lang.RunArgv(req.MemoryLimitMB),
		CPUMillis:   timeMs,
		WallMillis:  2*timeMs + 1000,
		OutputBytes: outputCap(req.Tests),
	}
	if lang.RSSLimit {
		run.MemoryKB = req.MemoryLimitMB * 1024
	}
	spec := protocol.Spec{SourceFile: lang.SourceFile, Source: req.Source, Compile: lang.Compile, Run: run}
	if u := lang.UnitTests; req.UnitTests != "" {
		spec.SourceFile, spec.Compile = u.SourceFile, u.Compile
		spec.Files = map[string]string{lang.SourceFile: u.Main, u.TestFile: req.UnitTests}
	}
	for i, t := range req.Tests {
		spec.Tests = append(spec.Tests, protocol.Test{ID: i + 1, Input: t.Input})
	}

	res := Result{Language: lang.ID, Total: len(req.Tests), TimeLimitMillis: timeMs, MemoryLimitMB: req.MemoryLimitMB}
	fail := func(format string, args ...any) Result {
		res.Verdict, res.Message = SE, fmt.Sprintf(format, args...)
		j.log.Error("sandbox failure", "message", res.Message)
		return res
	}

	budget := 20 * time.Second // container start and teardown
	if lang.Compile != nil {
		budget += time.Duration(lang.Compile.WallMillis) * time.Millisecond
	}
	budget += time.Duration(len(req.Tests)) * (time.Duration(run.WallMillis)*time.Millisecond + 500*time.Millisecond)
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	containerMB := max(req.MemoryLimitMB+lang.OverheadMB, lang.CompileMB)
	id, err := j.docker.Create(ctx, "judge-"+randomHex(6), j.containerConfig(containerMB))
	if err != nil {
		return fail("create sandbox: %v", err)
	}
	defer func() {
		rmCtx, rmCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer rmCancel()
		if err := j.docker.Remove(rmCtx, id); err != nil {
			j.log.Warn("remove sandbox", "id", id, "err", err)
		}
	}()

	stream, err := j.docker.Attach(ctx, id)
	if err != nil {
		return fail("attach sandbox: %v", err)
	}
	defer stream.Close()
	if err := j.docker.Start(ctx, id); err != nil {
		return fail("start sandbox: %v", err)
	}

	go func() {
		// Errors surface on the read side (no "done" event).
		_ = json.NewEncoder(stream).Encode(spec)
		_ = stream.CloseWrite()
	}()
	pr, pw := io.Pipe()
	runnerLog := &capped{max: 16 << 10}
	go func() { pw.CloseWithError(stream.Demux(pw, runnerLog)) }()
	defer pr.Close()

	dec := json.NewDecoder(pr)
	finished := false
	overLimit := 0
read:
	for {
		var ev protocol.Event
		if err := dec.Decode(&ev); err != nil {
			break
		}
		switch ev.Kind {
		case "compile":
			if ev.Status == protocol.StatusFailed {
				res.Verdict = CE
				res.CompileOutput = strings.TrimSpace(ev.Stderr + "\n" + ev.Message)
				return res
			}
		case "test":
			if ev.TestID < 1 || ev.TestID > len(req.Tests) {
				return fail("runner reported unknown test %d", ev.TestID)
			}
			var tr TestResult
			if req.UnitTests != "" {
				tr = judgeUnitTest(ev, lang)
			} else {
				tr = judgeTest(ev, req.Tests[ev.TestID-1], lang, req.Checker)
			}
			res.Tests = append(res.Tests, tr)
			if tr.Verdict == TLE || tr.Verdict == MLE {
				overLimit++
			}
			if tr.Verdict != AC && (!req.RunAll || overLimit == maxOverLimit) {
				_ = j.docker.Kill(ctx, id)
				finished = true
				break read
			}
		case "done":
			finished = true
			break read
		case "error":
			return fail("runner: %s", ev.Message)
		}
	}

	if !finished {
		if ctx.Err() != nil {
			return fail("sandbox did not finish within %s", budget)
		}
		// The runner died mid-test. If the container was OOM-killed, the
		// program took the runner down with it: that test exceeded memory.
		st, err := j.docker.Inspect(context.WithoutCancel(ctx), id)
		if err == nil && st.OOMKilled && len(res.Tests) < len(req.Tests) {
			res.Tests = append(res.Tests, TestResult{ID: len(res.Tests) + 1, Verdict: MLE, Reason: "sandbox ran out of memory"})
		} else {
			return fail("runner exited early (exit %d): %s", st.ExitCode, strings.TrimSpace(runnerLog.String()))
		}
	}

	res.Verdict = AC
	for _, t := range res.Tests {
		if t.Verdict == AC {
			res.Passed++
		} else if res.Verdict == AC {
			res.Verdict = t.Verdict
		}
		res.TimeMillis = max(res.TimeMillis, t.TimeMillis)
		res.MemoryKB = max(res.MemoryKB, t.MemoryKB)
	}
	if res.Verdict == AC && res.Passed != res.Total {
		return fail("runner returned %d of %d tests", len(res.Tests), res.Total)
	}
	return res
}

func judgeTest(ev protocol.Event, tc TestCase, lang *Language, chk checker.Spec) TestResult {
	tr := TestResult{
		ID: ev.TestID, TimeMillis: ev.CPUMillis, WallMillis: ev.WallMillis, MemoryKB: ev.MemoryKB,
		ExitCode: ev.ExitCode, Signal: ev.Signal,
		Output: truncate(ev.Stdout, outputPreviewBytes), Stderr: tail(ev.Stderr, stderrPreviewBytes),
	}
	switch ev.Status {
	case protocol.StatusOK:
		if ok, reason := checker.Check(chk, ev.Stdout, tc.Expected); ok {
			tr.Verdict = AC
		} else {
			tr.Verdict, tr.Reason = WA, reason
		}
	case protocol.StatusTLE:
		tr.Verdict = TLE
	case protocol.StatusMLE:
		tr.Verdict = MLE
	case protocol.StatusOLE:
		tr.Verdict, tr.Reason = OLE, "output is far larger than expected"
	case protocol.StatusRE:
		tr.Verdict = RE
		for _, m := range lang.MLEMarkers {
			if strings.Contains(ev.Stderr, m) {
				tr.Verdict = MLE
				break
			}
		}
		if tr.Verdict == RE {
			if ev.Signal != "" {
				tr.Reason = "killed by " + ev.Signal
			} else {
				tr.Reason = fmt.Sprintf("exit code %d", ev.ExitCode)
			}
		}
	default:
		tr.Verdict, tr.Reason = SE, "runner: "+string(ev.Status)
	}
	return tr
}

// judgeUnitTest reads the answer of UnitTests.Main.
func judgeUnitTest(ev protocol.Event, lang *Language) TestResult {
	tr := judgeTest(ev, TestCase{Expected: "ok"}, lang, checker.Spec{})
	tr.Output = "" // Main's answer, not something the submission printed
	switch {
	case tr.Verdict == WA:
		tr.Reason = "an assertion failed"
	case tr.Verdict == RE && ev.Signal == "" && ev.ExitCode == 1:
		tr.Reason = "raised an exception"
	}
	return tr
}

// containerConfig is the whole security posture of a sandbox, in Engine API
// terms. See docs/DESIGN.md §4 ⑥f.
func (j *Judge) containerConfig(memoryMB int64) map[string]any {
	mem := memoryMB << 20
	return map[string]any{
		"Image":           j.cfg.Image,
		"User":            "65534:65534", // nobody
		"WorkingDir":      protocol.WorkDir,
		"AttachStdin":     true,
		"AttachStdout":    true,
		"AttachStderr":    true,
		"OpenStdin":       true,
		"StdinOnce":       true,
		"NetworkDisabled": true,
		"Labels":          map[string]string{"skillradar.judge": "sandbox"},
		"HostConfig": map[string]any{
			"NetworkMode":    "none",
			"ReadonlyRootfs": true,
			"Tmpfs": map[string]string{
				protocol.WorkDir: fmt.Sprintf("rw,exec,nosuid,nodev,size=%dm,uid=65534,gid=65534", j.cfg.BoxMB),
				"/tmp":           "rw,noexec,nosuid,nodev,size=16m,uid=65534,gid=65534",
			},
			"CapDrop":      []string{"ALL"},
			"SecurityOpt":  []string{"no-new-privileges"},
			"PidsLimit":    j.cfg.PidsLimit,
			"Memory":       mem,
			"MemorySwap":   mem, // no swap
			"NanoCpus":     int64(j.cfg.CPUs * 1e9),
			"CgroupnsMode": "private",
			"IpcMode":      "private",
			"Ulimits":      []map[string]any{{"Name": "nofile", "Soft": 256, "Hard": 256}},
			"LogConfig":    map[string]any{"Type": "none"},
		},
	}
}

func outputCap(tests []TestCase) int64 {
	longest := 0
	for _, t := range tests {
		longest = max(longest, len(t.Expected))
	}
	return min(int64(64<<20), max(int64(64<<10), 2*int64(longest)+4<<10))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n:]
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// capped is a writer that keeps the first max bytes and drops the rest.
type capped struct {
	bytes.Buffer
	max int
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.max - c.Len(); room > 0 {
		c.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}
