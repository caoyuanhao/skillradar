package skills

import (
	"hash/fnv"
	"math"
	"strings"
)

// Boilerplate is the set of lines a company repeats across many of its
// postings (company blurb, mission statement, legal footer). A skill that
// appears only there ("Anduril is committed to ... computer vision ...")
// says nothing about the job, so such mentions are dropped when the line is
// in the intro or an "other" section. Requirement sections are never
// filtered, even if a company reuses the same requirement bullets.
type Boilerplate map[uint64]struct{}

// Boilerplate detection parameters.
const (
	BoilerplateMinLineLen   = 60   // blurbs are prose; short bullets never count
	BoilerplateMinShare     = 0.30 // line in >= 30% of the company's distinct postings
	BoilerplateMinDocs      = 3    // ... and in at least 3 of them
	BoilerplateMinCompanyNs = 5    // need this many distinct postings to judge
)

// LineKey fingerprints a line after normalization (ASCII lower-case,
// whitespace collapsed, list marker removed). ok is false for short lines.
func LineKey(line string) (uint64, bool) {
	l := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- "))
	if len(l) < BoilerplateMinLineLen {
		return 0, false
	}
	h := fnv.New64a()
	space := false
	for i := 0; i < len(l); i++ {
		c := l[i]
		if c == ' ' || c == '\t' {
			space = true
			continue
		}
		if space {
			h.Write([]byte{' '})
			space = false
		}
		if c >= 'A' && c <= 'Z' {
			c += 32
		}
		h.Write([]byte{c})
	}
	return h.Sum64(), true
}

// BuildBoilerplate finds lines shared by many of one company's postings.
// Identical descriptions (the same job posted in several locations) are
// counted once so they cannot make their own content look like boilerplate.
func BuildBoilerplate(texts []string) Boilerplate {
	distinct := make(map[string]struct{}, len(texts))
	for _, t := range texts {
		distinct[t] = struct{}{}
	}
	if len(distinct) < BoilerplateMinCompanyNs {
		return nil
	}
	counts := map[uint64]int{}
	for t := range distinct {
		seen := map[uint64]bool{}
		for _, line := range strings.Split(t, "\n") {
			if k, ok := LineKey(line); ok && !seen[k] {
				seen[k] = true
				counts[k]++
			}
		}
	}
	threshold := max(BoilerplateMinDocs, int(math.Ceil(BoilerplateMinShare*float64(len(distinct)))))
	bp := Boilerplate{}
	for k, n := range counts {
		if n >= threshold {
			bp[k] = struct{}{}
		}
	}
	return bp
}

// Contains reports whether line is boilerplate.
func (bp Boilerplate) Contains(line string) bool {
	if len(bp) == 0 {
		return false
	}
	k, ok := LineKey(line)
	if !ok {
		return false
	}
	_, hit := bp[k]
	return hit
}
