package normalize

import "testing"

func TestHTMLToText(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"empty", "  ", ""},
		{"paragraphs", "<p>Hello</p><p>World</p>", "Hello\n\nWorld"},
		{"entities decoded", "<p>R&amp;D &lt;3 &nbsp;teams</p>", "R&D <3 teams"},
		{"lists", "<h3>You will</h3><ul><li>Build APIs</li><li> Ship <b>fast</b> </li><li></li></ul>",
			"You will\n\n- Build APIs\n- Ship fast"},
		{"br", "line1<br>line2<br/>line3", "line1\nline2\nline3"},
		{"script and style dropped", "<style>p{}</style><p>Keep</p><script>alert(1)</script>", "Keep"},
		{"whitespace collapsed", "<div>\n\n  a \t  b  \n\n\n\n c </div>", "a b\n\nc"},
		{"inline elements stay inline", "Use <a href='#'>Go</a> and <code>SQL</code>.", "Use Go and SQL."},
		{"table cells", "<table><tr><td>A</td><td>B</td></tr></table>", "A B"},
		{"table rows on separate lines", "<table><tr><td>A</td></tr><tr><td>B</td></tr></table>", "A\n\nB"},
		{"blockquote is a block", "before<blockquote>quoted</blockquote>after", "before\nquoted\nafter"},
		{"malformed html", "<p>open <b>bold<p>next", "open bold\n\nnext"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := HTMLToText(c.in); got != c.want {
				t.Errorf("\n got %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestContentHashStable(t *testing.T) {
	a := ContentHash("SWE Intern", "Boston", HTMLToText("<p>Build</p>"))
	b := ContentHash(" SWE  Intern ", "Boston", HTMLToText("<div>  Build </div>"))
	if a != b {
		t.Error("formatting-only differences changed the hash")
	}
	if a == ContentHash("SWE Intern", "Boston", "Build more") {
		t.Error("text change did not change the hash")
	}
	if ContentHash("ab", "c", "") == ContentHash("a", "bc", "") {
		t.Error("field boundaries are ambiguous")
	}
	if len(a) != 64 {
		t.Errorf("hash length = %d", len(a))
	}
}
