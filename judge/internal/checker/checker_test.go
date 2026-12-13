package checker

import "testing"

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
