package sandbox

import (
	_ "embed"
	"strconv"

	"skillradar/judge/internal/protocol"
)

// Language describes how to build and run one language in the sandbox image.
type Language struct {
	ID         string
	Name       string
	Version    string
	SourceFile string
	// Compile is nil for languages without a separate build step.
	Compile *protocol.Command
	// RunArgv returns the command for a memory limit in MB.
	RunArgv func(memoryMB int64) []string

	// Time limits are given for C++; other languages get
	// limit × TimeFactor + TimeExtraMillis (as HackerRank-style OA platforms do).
	TimeFactor      float64
	TimeExtraMillis int64

	// ContainerMB is added to the problem's memory limit to size the container
	// (runtime baseline, the runner itself); CompileMB is the floor the build
	// step needs.
	OverheadMB int64
	CompileMB  int64

	// RSSLimit: the runner compares peak RSS with the limit. Off for the JVM,
	// whose -Xmx bounds the heap and whose baseline RSS is not the program's.
	RSSLimit bool
	// MLEMarkers in stderr turn a runtime error into a memory verdict.
	MLEMarkers []string

	// UnitTests is nil for languages that only judge whole programs.
	UnitTests *UnitTests
}

// UnitTests is how a language judges a function or a class instead of a whole
// program. The submission is saved as SourceFile and the problem's test file
// as TestFile. Main takes the place of the program: it runs the one test named
// on its standard input and answers "ok" or "failed", or exits non-zero.
type UnitTests struct {
	SourceFile string
	TestFile   string
	Main       string
	Compile    *protocol.Command
}

//go:embed unittest_main.py
var pythonUnitTestMain string

// pythonSyntaxCheck reports syntax errors as compile errors.
func pythonSyntaxCheck(file string) *protocol.Command {
	return &protocol.Command{
		Argv:      []string{"python3", "-I", "-B", "-c", "import sys; compile(open('" + file + "', 'rb').read(), '" + file + "', 'exec')"},
		CPUMillis: 5_000, WallMillis: 10_000,
	}
}

var jvmFlags = []string{"-XX:+UseSerialGC", "-XX:ActiveProcessorCount=1", "-XX:-UsePerfData", "-Xshare:auto"}

// Languages are the supported languages by ID.
var Languages = map[string]*Language{
	"cpp": {
		ID: "cpp", Name: "C++", Version: "g++ 14 (GNU++20)", SourceFile: "main.cpp",
		Compile: &protocol.Command{
			Argv:      []string{"g++", "-O2", "-std=gnu++20", "-pipe", "-o", "main", "main.cpp"},
			CPUMillis: 15_000, WallMillis: 25_000,
		},
		RunArgv:    func(int64) []string { return []string{"./main"} },
		TimeFactor: 1, OverheadMB: 16, CompileMB: 512,
		RSSLimit:   true,
		MLEMarkers: []string{"std::bad_alloc"},
	},
	"java": {
		ID: "java", Name: "Java", Version: "OpenJDK 25", SourceFile: "Main.java",
		Compile: &protocol.Command{
			Argv: append([]string{"javac", "-encoding", "UTF-8", "-J-Xmx256m"},
				append(prefixed("-J", jvmFlags), "Main.java")...),
			CPUMillis: 20_000, WallMillis: 30_000,
		},
		RunArgv: func(mb int64) []string {
			argv := append([]string{"java", "-Xmx" + strconv.FormatInt(mb, 10) + "m", "-Xss64m"}, jvmFlags...)
			return append(argv, "-XX:TieredStopAtLevel=1", "-cp", ".", "Main")
		},
		TimeFactor: 2, TimeExtraMillis: 500, OverheadMB: 256, CompileMB: 512,
		MLEMarkers: []string{"java.lang.OutOfMemoryError"},
	},
	"python": {
		ID: "python", Name: "Python", Version: "CPython 3.13", SourceFile: "main.py",
		Compile:    pythonSyntaxCheck("main.py"),
		RunArgv:    func(int64) []string { return []string{"python3", "-I", "-B", "main.py"} },
		TimeFactor: 5, OverheadMB: 32, CompileMB: 128,
		RSSLimit:   true,
		MLEMarkers: []string{"MemoryError"},
		UnitTests: &UnitTests{
			SourceFile: "solution.py", TestFile: "test_solution.py",
			Main: pythonUnitTestMain, Compile: pythonSyntaxCheck("solution.py"),
		},
	},
}

func prefixed(p string, xs []string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = p + x
	}
	return out
}
