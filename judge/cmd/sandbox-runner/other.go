//go:build !linux

// sandbox-runner only works on Linux (rlimits, cgroups, PID-1 reaping); it is
// built into the sandbox image. This stub keeps `go build ./...` working on
// other platforms.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "sandbox-runner runs only on Linux")
	os.Exit(1)
}
