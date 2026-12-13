package checker

import (
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	cases := []struct {
		name      string
		spec      Spec
		got, want string
		ok        bool
	}{
		{"tokens ignore layout", Spec{}, "1 2\n3\r\n", "1\n2 3", true},
		{"tokens differ", Spec{}, "1 2 4", "1 2 3", false},
		{"tokens too short", Spec{}, "1 2", "1 2 3", false},
		{"tokens too long", Spec{}, "1 2 3 4", "1 2 3", false},
		{"tokens empty", Spec{}, "\n", "", true},
		{"tokens case sensitive", Spec{}, "yes", "YES", false},
		{"lines trailing space and blank lines", Spec{Mode: Lines}, "a b  \r\nc\n\n\n", "a b\nc", true},
		{"lines layout matters", Spec{Mode: Lines}, "a\nb", "a b", false},
		{"lines inner spaces matter", Spec{Mode: Lines}, "a  b", "a b", false},
		{"exact crlf", Spec{Mode: Exact}, "a\r\nb\r\n", "a\nb\n", true},
		{"exact trailing newline", Spec{Mode: Exact}, "a\nb", "a\nb\n", false},
		{"float absolute", Spec{Mode: Float}, "0.3333333", "0.33333333", true},
		{"float relative", Spec{Mode: Float, Epsilon: 1e-6}, "1000000.5", "1000000.0", true},
		{"float off", Spec{Mode: Float}, "0.334", "0.333", false},
		{"float non-numeric tokens", Spec{Mode: Float}, "YES 1.0", "YES 1", true},
		{"float nan rejected", Spec{Mode: Float}, "nan", "1", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ok, reason := Check(c.spec, c.got, c.want)
			if ok != c.ok {
				t.Fatalf("Check(%q, %q) = %v (%s), want %v", c.got, c.want, ok, reason, c.ok)
			}
			if !ok && reason == "" {
				t.Fatal("a mismatch needs a reason")
			}
		})
	}
}

func TestValidate(t *testing.T) {
	if (Spec{Mode: "regex"}).Validate() == nil {
		t.Fatal("unknown mode accepted")
	}
	if (Spec{Mode: Float, Epsilon: -1}).Validate() == nil {
		t.Fatal("negative epsilon accepted")
	}
	if err := (Spec{Mode: Float, Epsilon: 1e-9}).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestFloatEdgeCases(t *testing.T) {
	cases := []struct {
		got, want string
		ok        bool
	}{
		{"1e-7", "0", true},       // within absolute 1e-6
		{"-0", "0", true},         // negative zero
		{"+1.5", "1.5", true},     // explicit plus sign
		{"1.5e0", "1.5", true},    // exponent form
		{"0x1p-2", "0.25", false}, // hex floats are not decimal output
		{"inf", "1e308", false},   // infinities never match a number
		{"1e400", "1e308", false}, // overflow is not a match
		{"1_000", "1000", false},  // no digit separators
		{"1.0000005", "1", true},  // relative/absolute within 1e-6
		{"1.000002", "1", false},
	}
	for _, c := range cases {
		if ok, reason := Check(Spec{Mode: Float}, c.got, c.want); ok != c.ok {
			t.Errorf("Float(%q, %q) = %v (%s), want %v", c.got, c.want, ok, reason, c.ok)
		}
	}
}

func TestReasonNeverQuotesExpected(t *testing.T) {
	want := "SECRET-ANSWER-12345"
	for _, m := range []Mode{Tokens, Lines, Exact, Float} {
		ok, reason := Check(Spec{Mode: m}, "wrong", want)
		if ok || strings.Contains(reason, "SECRET") {
			t.Errorf("%s: ok=%v reason=%q", m, ok, reason)
		}
	}
}

// Properties that must hold for any output: identical output is accepted in
// every mode, token comparison is symmetric, and a rejection always gives a
// reason that does not contain the expected output.
func FuzzCheck(f *testing.F) {
	for _, s := range [][2]string{{"1 2\n3", "1 2 3"}, {"a\r\nb\n\n", "a\nb"}, {"0.5", "0.50000001"}, {"", "\n"}, {"x", "y"}} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, got, want string) {
		for _, m := range []Mode{Tokens, Lines, Exact, Float} {
			if ok, reason := Check(Spec{Mode: m}, want, want); !ok {
				t.Fatalf("%s rejects identical output %q: %s", m, want, reason)
			}
			ok, reason := Check(Spec{Mode: m}, got, want)
			if !ok && reason == "" {
				t.Fatalf("%s: rejection without a reason", m)
			}
			if !ok && len(want) >= 12 && strings.Contains(reason, want) {
				t.Fatalf("%s: reason %q quotes the expected output", m, reason)
			}
		}
		a, _ := Check(Spec{}, got, want)
		b, _ := Check(Spec{}, want, got)
		if a != b {
			t.Fatalf("token comparison not symmetric for %q / %q", got, want)
		}
	})
}
