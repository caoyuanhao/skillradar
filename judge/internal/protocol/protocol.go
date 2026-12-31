// Package protocol is the contract between the judge and sandbox-runner, the
// small supervisor that runs as PID 1 inside every sandbox container.
//
// The judge writes one Spec as JSON to the container's stdin and reads one
// Event per line from its stdout. Expected outputs never enter the sandbox:
// the runner reports what the program printed and the judge compares it
// outside, so a submission cannot read the answers. Unit tests are the
// exception: they carry their answers and run next to the submission.
package protocol

// Spec is everything the runner needs for one submission.
type Spec struct {
	SourceFile string `json:"sourceFile"` // written under WorkDir
	Source     string `json:"source"`     // program text
	// Files are written next to the source: name -> text.
	Files   map[string]string `json:"files,omitempty"`
	Compile *Command          `json:"compile,omitempty"`
	Run     Command           `json:"run"`
	Tests   []Test            `json:"tests"`
}

// Command is a program to execute with its limits.
type Command struct {
	Argv []string `json:"argv"`
	// CPUMillis bounds user+system CPU time; 0 means no CPU limit beyond
	// WallMillis.
	CPUMillis int64 `json:"cpuMillis"`
	// WallMillis bounds elapsed time (catches sleeping and blocked programs).
	WallMillis int64 `json:"wallMillis"`
	// MemoryKB is the peak resident size the program may reach; 0 = unchecked.
	MemoryKB int64 `json:"memoryKB"`
	// OutputBytes caps stdout; more is reported as output limit exceeded.
	OutputBytes int64 `json:"outputBytes"`
}

// Test is one input fed to the program's stdin.
type Test struct {
	ID    int    `json:"id"`
	Input string `json:"input"`
}

// Status is the runner's view of one execution. It knows nothing about
// expected output, so it never says "accepted" or "wrong answer".
type Status string

const (
	StatusOK     Status = "ok"     // exited 0 within limits
	StatusTLE    Status = "tle"    // CPU or wall time exceeded
	StatusMLE    Status = "mle"    // memory limit exceeded (or OOM-killed)
	StatusOLE    Status = "ole"    // stdout larger than OutputBytes
	StatusRE     Status = "re"     // non-zero exit or killed by a signal
	StatusFailed Status = "failed" // compile step failed
	StatusSystem Status = "system" // the runner itself failed
)

// Event is one line of runner output.
type Event struct {
	Kind string `json:"kind"` // "compile", "test", "done", "error"

	TestID   int    `json:"testId,omitempty"`
	Status   Status `json:"status,omitempty"`
	ExitCode int    `json:"exitCode"`
	Signal   string `json:"signal,omitempty"`

	CPUMillis  int64 `json:"cpuMillis"`
	WallMillis int64 `json:"wallMillis"`
	MemoryKB   int64 `json:"memoryKB"`

	Stdout string `json:"stdout,omitempty"`
	// Stderr is the tail of standard error (compiler messages for "compile").
	Stderr string `json:"stderr,omitempty"`

	Message string `json:"message,omitempty"` // for "error"
}

// WorkDir is the writable, executable tmpfs inside the sandbox.
const WorkDir = "/box"
