package sandbox

import (
	"strings"
	"testing"

	"skillradar/judge/internal/checker"
	"skillradar/judge/internal/protocol"
)

func TestValidateDefaultsAndBounds(t *testing.T) {
	r := Request{Language: "cpp", Source: "int main(){}", Tests: []TestCase{{"", ""}}}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	if r.TimeLimitMillis != DefaultTimeMillis || r.MemoryLimitMB != DefaultMemoryMB {
		t.Fatalf("defaults not applied: %+v", r)
	}
	bad := []Request{
		{Language: "rust", Source: "x", Tests: r.Tests},
		{Language: "cpp", Source: "  ", Tests: r.Tests},
		{Language: "cpp", Source: strings.Repeat("x", MaxSourceBytes+1), Tests: r.Tests},
		{Language: "cpp", Source: "x"},
		{Language: "cpp", Source: "x", Tests: make([]TestCase, MaxTests+1)},
		{Language: "cpp", Source: "x", Tests: r.Tests, TimeLimitMillis: 50},
		{Language: "cpp", Source: "x", Tests: r.Tests, MemoryLimitMB: 4096},
		{Language: "cpp", Source: "x", Tests: r.Tests, Checker: checker.Spec{Mode: "regex"}},
		{Language: "cpp", Source: "x", Tests: []TestCase{{strings.Repeat("1", MaxTestDataBytes), "1"}}},
		{Language: "cpp", Source: "x", Tests: []TestCase{{"Test.test_a", ""}}, UnitTests: "x"}, // Python only
		{Language: "python", Source: "x", Tests: []TestCase{{" ", ""}}, UnitTests: "x"},
		{Language: "python", Source: "x", Tests: []TestCase{{"Test.test_a", "ok"}}, UnitTests: "x"},
		{Language: "python", Source: "x", Tests: []TestCase{{"Test.test_a", ""}}, UnitTests: strings.Repeat("x", MaxUnitTestBytes+1)},
	}
	for i, b := range bad {
		if b.Validate() == nil {
			t.Errorf("case %d accepted", i)
		}
	}
}

func TestJudgeTest(t *testing.T) {
	tc := TestCase{Input: "1 2", Expected: "3\n"}
	cases := []struct {
		name string
		lang string
		ev   protocol.Event
		want Verdict
	}{
		{"accepted", "cpp", protocol.Event{Status: protocol.StatusOK, Stdout: "3"}, AC},
		{"wrong", "cpp", protocol.Event{Status: protocol.StatusOK, Stdout: "4"}, WA},
		{"tle", "cpp", protocol.Event{Status: protocol.StatusTLE}, TLE},
		{"mle", "cpp", protocol.Event{Status: protocol.StatusMLE}, MLE},
		{"ole", "cpp", protocol.Event{Status: protocol.StatusOLE}, OLE},
		{"segfault", "cpp", protocol.Event{Status: protocol.StatusRE, Signal: "SIGSEGV", ExitCode: -1}, RE},
		{"bad_alloc is memory", "cpp", protocol.Event{Status: protocol.StatusRE, Signal: "SIGABRT", Stderr: "terminate called after throwing an instance of 'std::bad_alloc'"}, MLE},
		{"java OOM is memory", "java", protocol.Event{Status: protocol.StatusRE, ExitCode: 1, Stderr: "Exception in thread \"main\" java.lang.OutOfMemoryError: Java heap space"}, MLE},
		{"python MemoryError", "python", protocol.Event{Status: protocol.StatusRE, ExitCode: 1, Stderr: "MemoryError"}, MLE},
		{"python other error", "python", protocol.Event{Status: protocol.StatusRE, ExitCode: 1, Stderr: "ValueError"}, RE},
		{"runner trouble", "cpp", protocol.Event{Status: protocol.StatusSystem}, SE},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := judgeTest(c.ev, tc, Languages[c.lang], checker.Spec{})
			if tr.Verdict != c.want {
				t.Fatalf("got %s, want %s (%+v)", tr.Verdict, c.want, tr)
			}
			if tr.Verdict != AC && tr.Verdict != TLE && tr.Verdict != MLE && tr.Reason == "" {
				t.Fatal("failure without a reason")
			}
		})
	}
}

func TestJudgeUnitTest(t *testing.T) {
	cases := []struct {
		name   string
		ev     protocol.Event
		want   Verdict
		reason string
	}{
		{"passed", protocol.Event{Status: protocol.StatusOK, Stdout: "ok\n"}, AC, ""},
		{"assertion", protocol.Event{Status: protocol.StatusOK, Stdout: "failed\n", Stderr: "AssertionError: 1 != 2"}, WA, "an assertion failed"},
		{"exception", protocol.Event{Status: protocol.StatusRE, ExitCode: 1, Stderr: "KeyError: 3"}, RE, "raised an exception"},
		{"out of memory", protocol.Event{Status: protocol.StatusRE, ExitCode: 1, Stderr: "MemoryError"}, MLE, ""},
		{"killed", protocol.Event{Status: protocol.StatusRE, Signal: "SIGSEGV", ExitCode: -1}, RE, "killed by SIGSEGV"},
		{"too slow", protocol.Event{Status: protocol.StatusTLE}, TLE, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := judgeUnitTest(c.ev, Languages["python"])
			if tr.Verdict != c.want || tr.Reason != c.reason || tr.Output != "" || tr.Stderr != c.ev.Stderr {
				t.Fatalf("%+v", tr)
			}
		})
	}
}

func TestPreviewsAreBounded(t *testing.T) {
	ev := protocol.Event{Status: protocol.StatusOK, Stdout: strings.Repeat("a", 10_000), Stderr: strings.Repeat("e", 10_000)}
	tr := judgeTest(ev, TestCase{Expected: "a"}, Languages["cpp"], checker.Spec{})
	if len(tr.Output) > outputPreviewBytes+4 || len(tr.Stderr) > stderrPreviewBytes+4 {
		t.Fatalf("previews too long: %d, %d", len(tr.Output), len(tr.Stderr))
	}
}

func TestOutputCap(t *testing.T) {
	if got := outputCap([]TestCase{{Expected: "1"}}); got != 64<<10 {
		t.Fatalf("small expected: %d", got)
	}
	if got := outputCap([]TestCase{{Expected: strings.Repeat("1", 1<<20)}}); got != 2<<20+4<<10 {
		t.Fatalf("1 MB expected: %d", got)
	}
}

func TestContainerConfigLocksDown(t *testing.T) {
	j := New(nil, Config{Image: "img"}, nil)
	cfg := j.containerConfig(300)
	hc := cfg["HostConfig"].(map[string]any)
	checks := map[string]bool{
		"no network":      hc["NetworkMode"] == "none" && cfg["NetworkDisabled"] == true,
		"read-only":       hc["ReadonlyRootfs"] == true,
		"non-root":        cfg["User"] == "65534:65534",
		"no caps":         len(hc["CapDrop"].([]string)) == 1 && hc["CapDrop"].([]string)[0] == "ALL",
		"no new privs":    hc["SecurityOpt"].([]string)[0] == "no-new-privileges",
		"pids":            hc["PidsLimit"] == int64(64),
		"memory, no swap": hc["Memory"] == int64(300<<20) && hc["MemorySwap"] == int64(300<<20),
	}
	for name, ok := range checks {
		if !ok {
			t.Errorf("%s not set: %+v", name, hc)
		}
	}
}
