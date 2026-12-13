// Package checker decides whether a program's output matches the expected
// output. It runs in the judge, outside the sandbox.
package checker

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Mode selects the comparison.
type Mode string

const (
	// Tokens compares whitespace-separated tokens: line breaks, repeated
	// spaces and trailing whitespace do not matter. The default, as on most
	// online judges.
	Tokens Mode = "tokens"
	// Lines compares line by line, ignoring trailing whitespace on each line,
	// CRLF vs LF, and trailing blank lines.
	Lines Mode = "lines"
	// Exact compares bytes after normalizing CRLF to LF.
	Exact Mode = "exact"
	// Float compares tokens; tokens that parse as numbers in both outputs
	// match within Epsilon (absolute or relative).
	Float Mode = "float"
)

// Spec configures a comparison.
type Spec struct {
	Mode    Mode    `json:"mode,omitempty"`
	Epsilon float64 `json:"epsilon,omitempty"` // Float only; default 1e-6
}

// Validate rejects unknown modes and bad tolerances.
func (s Spec) Validate() error {
	switch s.Mode {
	case "", Tokens, Lines, Exact:
	case Float:
		if s.Epsilon < 0 || s.Epsilon > 1 || math.IsNaN(s.Epsilon) {
			return fmt.Errorf("epsilon must be in [0, 1]")
		}
	default:
		return fmt.Errorf("unknown checker mode %q", s.Mode)
	}
	return nil
}

// Check reports whether got matches want, and a short reason when it does
// not (safe to show the user: it never includes the expected output).
func Check(s Spec, got, want string) (bool, string) {
	switch s.Mode {
	case Exact:
		if crlf(got) == crlf(want) {
			return true, ""
		}
		return false, "output differs"
	case Lines:
		return compareLines(got, want)
	case Float:
		eps := s.Epsilon
		if eps == 0 {
			eps = 1e-6
		}
		return compareTokens(got, want, func(a, b string) bool { return a == b || floatEqual(a, b, eps) })
	default:
		return compareTokens(got, want, func(a, b string) bool { return a == b })
	}
}

func crlf(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

func compareTokens(got, want string, eq func(a, b string) bool) (bool, string) {
	g, w := strings.Fields(got), strings.Fields(want)
	for i := 0; i < len(g) && i < len(w); i++ {
		if !eq(g[i], w[i]) {
			return false, fmt.Sprintf("token %d differs", i+1)
		}
	}
	switch {
	case len(g) < len(w):
		return false, fmt.Sprintf("output too short: %d of %d tokens", len(g), len(w))
	case len(g) > len(w):
		return false, fmt.Sprintf("output too long: %d tokens, expected %d", len(g), len(w))
	}
	return true, ""
}

func compareLines(got, want string) (bool, string) {
	g, w := normLines(got), normLines(want)
	for i := 0; i < len(g) && i < len(w); i++ {
		if g[i] != w[i] {
			return false, fmt.Sprintf("line %d differs", i+1)
		}
	}
	if len(g) != len(w) {
		return false, fmt.Sprintf("%d lines, expected %d", len(g), len(w))
	}
	return true, ""
}

func normLines(s string) []string {
	lines := strings.Split(crlf(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t\r")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// decimal is plain decimal notation. strconv.ParseFloat also accepts hex
// floats ("0x1p-2"), digit separators ("1_000") and "inf"/"nan", none of
// which a correct program prints.
var decimal = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`)

func floatEqual(a, b string, eps float64) bool {
	if !decimal.MatchString(a) || !decimal.MatchString(b) {
		return false
	}
	x, err1 := strconv.ParseFloat(a, 64)
	y, err2 := strconv.ParseFloat(b, 64)
	if err1 != nil || err2 != nil || math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
		return false
	}
	d := math.Abs(x - y)
	return d <= eps || d <= eps*math.Abs(y)
}
