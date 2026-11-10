// Package normalize turns ATS HTML into stable plain text and computes the
// content hash used for change detection.
//
// Stability matters more than beauty: the same posting must always produce
// the same text, or every sync would create a spurious new version.
package normalize

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// blockAtoms start and end on their own line. <li> is deliberately absent:
// it only gets a "- " prefix so list items stay on consecutive lines.
var blockAtoms = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.Section: true, atom.Article: true,
	atom.Header: true, atom.Footer: true, atom.Ul: true, atom.Ol: true,
	atom.Table: true, atom.Tr: true, atom.Blockquote: true,
	atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
	atom.Pre: true, atom.Hr: true, atom.Dl: true, atom.Dt: true, atom.Dd: true,
}

var skipAtoms = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Template: true, atom.Iframe: true,
}

var (
	spaceRun   = regexp.MustCompile(`[ \t\f\v\x{00A0}\x{2000}-\x{200B}\x{202F}\x{205F}\x{3000}]+`)
	blankLines = regexp.MustCompile(`\n{3,}`)
)

// HTMLToText converts HTML to plain text: block elements become line breaks,
// list items get a "- " prefix, scripts/styles are dropped, whitespace is
// collapsed. Malformed HTML is tolerated (the parser is the HTML5 algorithm).
func HTMLToText(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	doc, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return collapse(s)
	}
	var b strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		switch n.Type {
		case html.TextNode:
			b.WriteString(n.Data)
			return
		case html.ElementNode:
			if skipAtoms[n.DataAtom] {
				return
			}
			switch {
			case n.DataAtom == atom.Br:
				b.WriteString("\n")
				return
			case n.DataAtom == atom.Li:
				b.WriteString("\n- ")
			case n.DataAtom == atom.Td || n.DataAtom == atom.Th:
				b.WriteString(" ")
			case blockAtoms[n.DataAtom]:
				b.WriteString("\n")
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if n.Type == html.ElementNode && blockAtoms[n.DataAtom] {
			b.WriteString("\n")
		}
	}
	walk(doc)
	return collapse(b.String())
}

func collapse(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		l = spaceRun.ReplaceAllString(l, " ")
		l = strings.TrimFunc(l, unicode.IsSpace)
		if l == "-" { // empty list item
			l = ""
		}
		lines[i] = l
	}
	s = strings.Join(lines, "\n")
	s = blankLines.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// ContentHash identifies a version of a posting. Only fields that matter to a
// reader (title, location, description text) participate; URLs, department
// labels and ATS timestamps do not, so they never create new versions.
func ContentHash(title, location, text string) string {
	h := sha256.New()
	for _, part := range []string{collapse(title), collapse(location), text} {
		h.Write([]byte(part))
		h.Write([]byte{0}) // separator: ("ab","c") != ("a","bc")
	}
	return hex.EncodeToString(h.Sum(nil))
}
