package sandbox

// Integration and security tests against a real Docker daemon and the sandbox
// image. They are skipped unless JUDGE_IT=1; scripts/test-sandbox.sh runs them
// in a Linux container with the Docker socket mounted.
//
// The security cases are the P5 acceptance criteria (docs/DESIGN.md §12):
// network, fork bomb, timeouts, memory, plus output floods, the filesystem,
// privileges, leftover processes and environment leaks.

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"skillradar/judge/internal/checker"
	"skillradar/judge/internal/docker"
)

func newJudge(t *testing.T) *Judge {
	t.Helper()
	if os.Getenv("JUDGE_IT") != "1" {
		t.Skip("set JUDGE_IT=1 to run sandbox integration tests (needs Docker and the sandbox image)")
	}
	cli, err := docker.New(os.Getenv("DOCKER_HOST"))
	if err != nil {
		t.Fatal(err)
	}
	image := os.Getenv("JUDGE_SANDBOX_IMAGE")
	if image == "" {
		image = "skillradar/judge-sandbox:2"
	}
	j := New(cli, Config{Image: image, Workers: 4}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := j.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	return j
}

func run(t *testing.T, j *Judge, req Request) Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	res, err := j.Run(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func expect(t *testing.T, res Result, want Verdict) {
	t.Helper()
	if res.Verdict != want {
		t.Fatalf("verdict %s, want %s\nmessage: %s\ncompile: %s\ntests: %+v", res.Verdict, want, res.Message, res.CompileOutput, res.Tests)
	}
}

var sumTests = []TestCase{{"1 2\n", "3\n"}, {"40 2\n", "42\n"}, {"-5 5\n", "0\n"}}

const (
	cppSum    = "#include <iostream>\nint main(){long long a,b;std::cin>>a>>b;std::cout<<a+b<<'\\n';}\n"
	javaSum   = "import java.util.*;\npublic class Main{public static void main(String[] x){Scanner s=new Scanner(System.in);System.out.println(s.nextLong()+s.nextLong());}}\n"
	pythonSum = "a, b = map(int, input().split())\nprint(a + b)\n"
)

func TestIntegrationAccepted(t *testing.T) {
	j := newJudge(t)
	for lang, src := range map[string]string{"cpp": cppSum, "java": javaSum, "python": pythonSum} {
		t.Run(lang, func(t *testing.T) {
			res := run(t, j, Request{Language: lang, Source: src, Tests: sumTests})
			expect(t, res, AC)
			if res.Passed != 3 || len(res.Tests) != 3 {
				t.Fatalf("passed %d of %d", res.Passed, len(res.Tests))
			}
			t.Logf("%s: max %d ms CPU, %d KB, judged in %d ms", lang, res.TimeMillis, res.MemoryKB, res.JudgeMillis)
		})
	}
}

func TestIntegrationVerdicts(t *testing.T) {
	j := newJudge(t)
	cases := []struct {
		name, lang, src string
		want            Verdict
	}{
		{"wrong answer", "python", "a, b = map(int, input().split())\nprint(a - b)\n", WA},
		{"cpp compile error", "cpp", "int main(){ return x; }\n", CE},
		{"java compile error", "java", "public class Main { void f() { int x = \"s\"; } }\n", CE},
		{"python syntax error", "python", "def f(:\n  pass\n", CE},
		{"cpp segfault", "cpp", "int main(){ volatile int* p = nullptr; return *p; }\n", RE},
		{"cpp nonzero exit", "cpp", "int main(){ return 3; }\n", RE},
		{"python exception", "python", "raise ValueError('boom')\n", RE},
		{"java exception", "java", "public class Main{public static void main(String[] a){throw new RuntimeException(\"boom\");}}\n", RE},
		{"java stack overflow", "java", "public class Main{static int f(int n){return f(n+1)+1;}public static void main(String[] a){f(0);}}\n", RE},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// None of these is about time: a busy machine gets plenty.
			res := run(t, j, Request{Language: c.lang, Source: c.src, Tests: sumTests, TimeLimitMillis: 3000})
			expect(t, res, c.want)
			if c.want == CE && res.CompileOutput == "" {
				t.Fatal("compile error without compiler output")
			}
		})
	}
}

func TestIntegrationStopOnFirstFailure(t *testing.T) {
	j := newJudge(t)
	src := "a, b = map(int, input().split())\nprint(a + b if a != 40 else 0)\n"
	res := run(t, j, Request{Language: "python", Source: src, Tests: sumTests})
	expect(t, res, WA)
	if len(res.Tests) != 2 {
		t.Fatalf("ran %d tests, want to stop after the 2nd", len(res.Tests))
	}
	res = run(t, j, Request{Language: "python", Source: src, Tests: sumTests, RunAll: true})
	if len(res.Tests) != 3 || res.Passed != 2 {
		t.Fatalf("runAll: ran %d, passed %d", len(res.Tests), res.Passed)
	}
	// An endless loop doesn't get the full time limit of every test.
	loop := "a, b = map(int, input().split())\nwhile a: pass\nprint(b)\n"
	tests := []TestCase{{"0 1", "1"}, {"1 1", "1"}, {"1 1", "1"}, {"0 2", "2"}, {"1 1", "1"}, {"0 3", "3"}}
	res = run(t, j, Request{Language: "python", Source: loop, Tests: tests, TimeLimitMillis: 100, RunAll: true})
	expect(t, res, TLE)
	if len(res.Tests) != 5 || res.Passed != 2 || res.Total != 6 {
		t.Fatalf("runAll: ran %d of %d, passed %d, want to stop at the 3rd timeout", len(res.Tests), res.Total, res.Passed)
	}
}

func TestIntegrationFloatChecker(t *testing.T) {
	j := newJudge(t)
	res := run(t, j, Request{Language: "python", Source: "print(1/3)\n",
		Tests: []TestCase{{"", "0.333333333"}}, Checker: checker.Spec{Mode: checker.Float}})
	expect(t, res, AC)
}

const pythonUnitTests = `import unittest

from solution import Counter, double


class Test(unittest.TestCase):
    def test_small(self):
        self.assertEqual(double(2), 4)

    def test_zero(self):
        self.assertEqual(double(0), 0)


class CounterTest(unittest.TestCase):
    def test_counts(self):
        c = Counter()
        c.add()
        c.add()
        self.assertEqual(c.total, 2)
`

const pythonCounter = `
class Counter:
    def __init__(self):
        self.total = 0

    def add(self):
        self.total += 1
`

func TestIntegrationUnitTests(t *testing.T) {
	j := newJudge(t)
	names := []TestCase{{"Test.test_small", ""}, {"Test.test_zero", ""}, {"CounterTest.test_counts", ""}}
	cases := []struct {
		name, double string
		want         Verdict
		tests        string // verdict of each test
		stderr       string // of the first test
	}{
		{"accepted", "def double(x): return 2 * x", AC, "AC AC AC", ""},
		{"print does not matter", "def double(x):\n    print('ok', x)\n    return 2 * x\nprint('failed')", AC, "AC AC AC", "ok 2"},
		{"wrong answer", "def double(x): return x + 1", WA, "WA WA AC", "AssertionError: 3 != 4"},
		{"exception", "def double(x): return 4 // x + 2", RE, "AC RE AC", ""},
		{"exit", "import sys\ndef double(x): sys.exit()", RE, "RE RE AC", "SystemExit"},
		{"exit on import", "import sys\ndef double(x): return 2 * x\nsys.exit()", RE, "RE RE RE", "SystemExit"},
		{"missing name", "def triple(x): return 3 * x", RE, "RE RE RE", "cannot import name 'double'"},
		{"endless", "def double(x):\n    while x: pass\n    return 0", TLE, "TLE AC AC", ""},
		{"deep recursion", "def double(x): return double(x) + 1", RE, "RE RE AC", "RecursionError"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			res := run(t, j, Request{
				Language: "python", Source: c.double + "\n" + pythonCounter, UnitTests: pythonUnitTests,
				Tests: names, TimeLimitMillis: 200, RunAll: true,
			})
			expect(t, res, c.want)
			var got []string
			for _, tr := range res.Tests {
				got = append(got, string(tr.Verdict))
				if tr.Output != "" {
					t.Errorf("output leaks the runner's answer: %q", tr.Output)
				}
			}
			if strings.Join(got, " ") != c.tests {
				t.Errorf("tests %v, want %s", got, c.tests)
			}
			if !strings.Contains(res.Tests[0].Stderr, c.stderr) {
				t.Errorf("stderr %q does not mention %q", res.Tests[0].Stderr, c.stderr)
			}
		})
	}
	t.Run("syntax error", func(t *testing.T) {
		res := run(t, j, Request{Language: "python", Source: "def double(x)\n    return 2", UnitTests: pythonUnitTests, Tests: names})
		expect(t, res, CE)
		if !strings.Contains(res.CompileOutput, "solution.py\", line 1") {
			t.Fatalf("compile output does not point at the submission: %s", res.CompileOutput)
		}
	})
}

func TestIntegrationLargeInput(t *testing.T) {
	j := newJudge(t)
	var in strings.Builder
	n := 1_000_000
	fmt.Fprintln(&in, n)
	for i := range n {
		fmt.Fprintf(&in, "%d ", i)
	}
	src := "#include <cstdio>\nint main(){int n;scanf(\"%d\",&n);long long s=0;for(int i=0;i<n;i++){int x;scanf(\"%d\",&x);s+=x;}printf(\"%lld\\n\",s);}\n"
	res := run(t, j, Request{Language: "cpp", Source: src,
		Tests: []TestCase{{in.String(), fmt.Sprint(int64(n) * int64(n-1) / 2)}}})
	expect(t, res, AC)
}

// --- security and limits ---

func TestSecurityTimeLimits(t *testing.T) {
	j := newJudge(t)
	cases := map[string]struct{ lang, src string }{
		"cpp busy loop":    {"cpp", "int main(){ volatile unsigned long x=0; for(;;) x++; }\n"},
		"java busy loop":   {"java", "public class Main{public static void main(String[] a){long x=0;while(true){x++;}}}\n"},
		"python busy loop": {"python", "while True:\n    pass\n"},
		// Uses no CPU: only the wall-clock limit catches it.
		"python sleep":    {"python", "import time\ntime.sleep(60)\n"},
		"blocked forever": {"cpp", "#include <unistd.h>\nint main(){ pause(); }\n"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			res := run(t, j, Request{Language: c.lang, Source: c.src, Tests: sumTests[:1], TimeLimitMillis: 500})
			expect(t, res, TLE)
			// limit × factor, ×2 + 1 s wall, plus compile and container start.
			if d := time.Since(start); d > 30*time.Second {
				t.Fatalf("took %s to stop", d)
			}
		})
	}
}

func TestSecurityMemoryLimits(t *testing.T) {
	j := newJudge(t)
	cases := map[string]struct{ lang, src string }{
		"cpp touches 1 GB": {"cpp", "#include <vector>\n#include <cstdio>\nint main(){ std::vector<char> v(1<<30, 1); printf(\"%d\\n\", v[12345]); }\n"},
		"cpp grows slowly": {"cpp", "#include <vector>\n#include <cstdio>\nint main(){ std::vector<std::vector<char>> v; for(;;) v.emplace_back(1<<20, 1); }\n"},
		"python list":      {"python", "x = []\nwhile True:\n    x.append(bytearray(1 << 20))\n"},
		"java heap":        {"java", "import java.util.*;public class Main{public static void main(String[] a){List<long[]> l=new ArrayList<>();while(true){l.add(new long[1<<17]);}}}\n"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			res := run(t, j, Request{Language: c.lang, Source: c.src, Tests: sumTests[:1], MemoryLimitMB: 64, TimeLimitMillis: 5000})
			expect(t, res, MLE)
		})
	}
}

func TestSecurityForkBomb(t *testing.T) {
	j := newJudge(t)
	cases := map[string]struct{ lang, src string }{
		"cpp fork":    {"cpp", "#include <unistd.h>\nint main(){ for(;;) fork(); }\n"},
		"python fork": {"python", "import os\nwhile True:\n    try:\n        os.fork()\n    except OSError:\n        pass\n"},
		"cpp threads": {"cpp", "#include <thread>\n#include <vector>\n#include <chrono>\nint main(){ std::vector<std::thread> v; for(;;) v.emplace_back([]{ std::this_thread::sleep_for(std::chrono::hours(1)); }); }\n"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			res := run(t, j, Request{Language: c.lang, Source: c.src, Tests: sumTests[:1], TimeLimitMillis: 1000})
			if res.Verdict != TLE && res.Verdict != RE {
				t.Fatalf("verdict %s, want TLE or RE: %+v %s", res.Verdict, res.Tests, res.Message)
			}
		})
	}
	// The judge and Docker are still healthy afterwards.
	expect(t, run(t, j, Request{Language: "cpp", Source: cppSum, Tests: sumTests}), AC)
}

func TestSecurityOutputFlood(t *testing.T) {
	j := newJudge(t)
	res := run(t, j, Request{Language: "python", Source: "import sys\nwhile True:\n    sys.stdout.write('x' * 65536)\n", Tests: sumTests[:1]})
	expect(t, res, OLE)
	// stderr is kept as a bounded tail, not buffered whole.
	res = run(t, j, Request{Language: "cpp", Source: "#include <cstdio>\nint main(){ for(int i=0;i<200000;i++) fprintf(stderr, \"noise %d\\n\", i); puts(\"3\"); }\n", Tests: sumTests[:1], TimeLimitMillis: 3000})
	expect(t, res, AC)
	if len(res.Tests[0].Stderr) > 4<<10 {
		t.Fatalf("stderr preview is %d bytes", len(res.Tests[0].Stderr))
	}
}

func TestSecurityNoNetwork(t *testing.T) {
	j := newJudge(t)
	src := `import socket
out = []
for host, port in [("1.1.1.1", 53), ("8.8.8.8", 443), ("host.docker.internal", 8080), ("172.17.0.1", 2375)]:
    try:
        socket.create_connection((host, port), timeout=2).close()
        out.append("open")
    except OSError:
        out.append("blocked")
try:
    socket.getaddrinfo("example.com", 80)
    out.append("dns")
except OSError:
    out.append("nodns")
ifaces = sorted(name for _, name in socket.if_nameindex())
print(" ".join(out), ",".join(ifaces))
`
	res := run(t, j, Request{Language: "python", Source: src, TimeLimitMillis: 5000,
		Tests: []TestCase{{"", "blocked blocked blocked blocked nodns lo"}}})
	expect(t, res, AC)
}

func TestSecurityFilesystem(t *testing.T) {
	j := newJudge(t)
	src := `import os
def attempt(path, size=1):
    try:
        with open(path, "wb") as f:
            f.write(b"x" * size)
        return "wrote"
    except OSError:
        return "denied"
print(attempt("/etc/passwd"), attempt("/usr/bin/evil"), attempt("/evil"),
      attempt("/box/ok"), attempt("/box/huge", 200 << 20), attempt("/tmp/ok"))
# /tmp is noexec: a dropped binary cannot run from there.
import shutil, subprocess
shutil.copy("/bin/true", "/tmp/t"); os.chmod("/tmp/t", 0o755)
try:
    subprocess.run(["/tmp/t"]); print("exec")
except PermissionError:
    print("noexec")
`
	res := run(t, j, Request{Language: "python", Source: src, TimeLimitMillis: 5000,
		Tests: []TestCase{{"", "denied denied denied wrote denied wrote\nnoexec"}}})
	expect(t, res, AC)
}

func TestSecurityPrivileges(t *testing.T) {
	j := newJudge(t)
	src := `import os, resource
status = dict(l.split(":\t", 1) for l in open("/proc/self/status").read().splitlines() if ":\t" in l)
print(os.getuid(), os.getgid(), status["CapEff"].strip(), status["CapBnd"].strip(), status["NoNewPrivs"].strip(), status["Seccomp"].strip())
print("core dumps", *resource.getrlimit(resource.RLIMIT_CORE)) # 1 turns them off even where they go to a program
`
	res := run(t, j, Request{Language: "python", Source: src,
		Tests: []TestCase{{"", "65534 65534 0000000000000000 0000000000000000 1 2\ncore dumps 1 1"}}})
	expect(t, res, AC)
}

func TestSecurityNoSecretsInEnvironment(t *testing.T) {
	t.Setenv("JUDGE_SECRET_CANARY", "s3cret")
	j := newJudge(t)
	src := `import os
print(sorted(os.environ))
print(any("s3cret" in open(f"/proc/{p}/environ", "rb").read().decode(errors="ignore")
          for p in os.listdir("/proc") if p.isdigit() and os.access(f"/proc/{p}/environ", os.R_OK)))
`
	res := run(t, j, Request{Language: "python", Source: src,
		Tests: []TestCase{{"", "['HOME', 'LANG', 'LC_CTYPE', 'PATH', 'TMPDIR']\nFalse"}}})
	if res.Verdict != AC {
		// LC_CTYPE is set by Python's UTF-8 mode on some builds; accept without it.
		res = run(t, j, Request{Language: "python", Source: src,
			Tests: []TestCase{{"", "['HOME', 'LANG', 'PATH', 'TMPDIR']\nFalse"}}})
	}
	expect(t, res, AC)
}

// A test must not be able to leave a process behind that affects the next one.
func TestSecurityNoLeftoverProcesses(t *testing.T) {
	j := newJudge(t)
	src := `import os, time
if not os.path.exists("/box/first"):
    open("/box/first", "w").close()
    if os.fork() == 0:
        os.setsid()
        if os.fork() == 0:
            time.sleep(1)
            open("/box/leaked", "w").close()
        os._exit(0)
    print("first")
else:
    time.sleep(1.5)
    print("leaked" if os.path.exists("/box/leaked") else "clean")
`
	res := run(t, j, Request{Language: "python", Source: src, TimeLimitMillis: 2000,
		Tests: []TestCase{{"", "first"}, {"", "clean"}}})
	expect(t, res, AC)
}

func TestIntegrationConcurrent(t *testing.T) {
	j := newJudge(t)
	var wg sync.WaitGroup
	results := make([]Result, 6)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			results[i], _ = j.Run(ctx, Request{Language: "python", Source: pythonSum, Tests: sumTests})
		}()
	}
	wg.Wait()
	for i, r := range results {
		if r.Verdict != AC {
			t.Fatalf("run %d: %s %s", i, r.Verdict, r.Message)
		}
	}
}
