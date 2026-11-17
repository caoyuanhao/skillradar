package skills

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"skillradar/ingestion/internal/ahocorasick"
)

// Requirement is how strongly a posting asks for a skill.
type Requirement string

const (
	Required  Requirement = "required"
	Preferred Requirement = "preferred"
	Mentioned Requirement = "mentioned" // responsibilities, intro, company blurb
)

func (r Requirement) rank() int {
	switch r {
	case Required:
		return 3
	case Preferred:
		return 2
	default:
		return 1
	}
}

// Mention is one accepted match in the text.
type Mention struct {
	SkillID string
	Term    string // text as it appeared
	Start   int
	End     int
	Section Section
}

// Hit aggregates all mentions of one skill in a posting.
type Hit struct {
	SkillID     string
	Requirement Requirement
	Mentions    int
	FirstOffset int
}

// Result is everything extracted from one posting.
type Result struct {
	Hits     []Hit
	Mentions []Mention
	MinYears *int // smallest "N+ years" found in requirement lines
	// BoilerplateDropped counts mentions ignored because they were in
	// company boilerplate (see Boilerplate).
	BoilerplateDropped int
}

type termKind uint8

const (
	kindInsensitive termKind = iota
	kindCase
	kindCtx
	kindPattern
)

type term struct {
	skill *Skill
	kind  termKind
	text  string
}

// Extractor is immutable and safe for concurrent use.
type Extractor struct {
	tax       *Taxonomy
	lowerAC   *ahocorasick.Matcher // over ASCII-lower-cased text
	lowerTerm []term
	caseAC    *ahocorasick.Matcher // over original text
	caseTerm  []term
	patterned []*Skill // skills with paraphrase patterns
	// ContextWindow: an ambiguous (ctx) term counts only if another accepted
	// mention starts or ends within this many bytes.
	ContextWindow int
}

func NewExtractor(t *Taxonomy) *Extractor {
	e := &Extractor{tax: t, ContextWindow: 80}
	var lowerPats, casePats []string
	for i := range t.Skills {
		s := &t.Skills[i]
		for _, tm := range s.insensitiveTerms() {
			lowerPats = append(lowerPats, tm)
			e.lowerTerm = append(e.lowerTerm, term{skill: s, kind: kindInsensitive, text: tm})
		}
		for _, tm := range s.Case {
			casePats = append(casePats, tm)
			e.caseTerm = append(e.caseTerm, term{skill: s, kind: kindCase, text: tm})
		}
		if len(s.patterns) > 0 {
			e.patterned = append(e.patterned, s)
		}
		for _, tm := range s.Ctx {
			casePats = append(casePats, tm)
			e.caseTerm = append(e.caseTerm, term{skill: s, kind: kindCtx, text: tm})
		}
	}
	e.lowerAC = ahocorasick.Build(lowerPats)
	e.caseAC = ahocorasick.Build(casePats)
	return e
}

func (e *Extractor) Taxonomy() *Taxonomy { return e.tax }

func isWord(b byte) bool {
	return b == '_' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// asciiLower lower-cases ASCII letters only, so byte offsets stay aligned
// with the original (Unicode lower-casing can change byte lengths).
func asciiLower(s string) []byte {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return b
}

// bounded reports whether text[start:end] stands as a whole token. For
// case-insensitive terms ending in a letter, a plural "s" is tolerated
// ("LLMs", "GPUs", "microservice" -> "microservices").
func bounded(text []byte, start, end int, plural bool) (int, bool) {
	if start > 0 && isWord(text[start-1]) && isWord(text[start]) {
		return end, false
	}
	if end >= len(text) || !isWord(text[end]) || !isWord(text[end-1]) {
		return end, true
	}
	if plural && (text[end] == 's' || text[end] == 'S') && (end+1 >= len(text) || !isWord(text[end+1])) {
		last := text[end-1] | 0x20
		if last >= 'a' && last <= 'z' {
			return end + 1, true
		}
	}
	return end, false
}

type candidate struct {
	ahocorasick.Match
	t term
}

// Extract finds skills in normalized plain text (see package normalize).
func (e *Extractor) Extract(text string) Result { return e.ExtractWith(text, nil) }

// ExtractWith is Extract with company boilerplate filtering: mentions on a
// boilerplate line in the intro or an "other" section are dropped.
func (e *Extractor) ExtractWith(text string, bp Boilerplate) Result {
	raw := []byte(text)
	lower := asciiLower(text)

	var cands []candidate
	add := func(ms []ahocorasick.Match, terms []term, plural bool) {
		for _, m := range ms {
			end, ok := bounded(raw, m.Start, m.End, plural)
			if !ok {
				continue
			}
			t := terms[m.Pattern]
			if excluded(t.skill, text, m.Start, end) {
				continue
			}
			cands = append(cands, candidate{Match: ahocorasick.Match{Pattern: m.Pattern, Start: m.Start, End: end}, t: t})
		}
	}
	add(e.lowerAC.FindAll(lower), e.lowerTerm, true)
	add(e.caseAC.FindAll(raw), e.caseTerm, false)

	// leftmost-longest across both automata
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].Start != cands[j].Start {
			return cands[i].Start < cands[j].Start
		}
		if cands[i].End != cands[j].End {
			return cands[i].End > cands[j].End
		}
		return cands[i].t.kind < cands[j].t.kind // prefer unambiguous on ties
	})
	var picked []candidate
	end := -1
	for _, c := range cands {
		if c.Start >= end {
			picked = append(picked, c)
			end = c.End
		}
	}

	// ambiguous terms need a nearby unambiguous mention
	var anchors []int
	for _, c := range picked {
		if c.t.kind != kindCtx {
			anchors = append(anchors, c.Start)
		}
	}
	near := func(pos int) bool {
		i := sort.SearchInts(anchors, pos-e.ContextWindow)
		return i < len(anchors) && anchors[i] <= pos+e.ContextWindow
	}

	lineStarts := lineOffsets(text)
	picked = append(picked, e.patternMatches(text, lineStarts, picked)...)
	sort.SliceStable(picked, func(i, j int) bool { return picked[i].Start < picked[j].Start })

	sections := LineSections(text)
	lineOf := func(off int) int { return sort.SearchInts(lineStarts, off+1) - 1 }
	bpLine := map[int]bool{}
	isBoilerplate := func(li int) bool {
		if len(bp) == 0 {
			return false
		}
		if v, ok := bpLine[li]; ok {
			return v
		}
		end := len(text)
		if li+1 < len(lineStarts) {
			end = lineStarts[li+1] - 1
		}
		v := bp.Contains(text[lineStarts[li]:end])
		bpLine[li] = v
		return v
	}

	var res Result
	byID := map[string]*Hit{}
	for _, c := range picked {
		if c.t.kind == kindCtx && !near(c.Start) {
			continue
		}
		li := lineOf(c.Start)
		sec := sections[li]
		if (sec == SectionIntro || sec == SectionOther) && isBoilerplate(li) {
			res.BoilerplateDropped++
			continue
		}
		res.Mentions = append(res.Mentions, Mention{SkillID: c.t.skill.ID, Term: text[c.Start:c.End], Start: c.Start, End: c.End, Section: sec})
		req := requirementFor(sec)
		h := byID[c.t.skill.ID]
		if h == nil {
			h = &Hit{SkillID: c.t.skill.ID, Requirement: req, FirstOffset: c.Start}
			byID[c.t.skill.ID] = h
		}
		h.Mentions++
		if req.rank() > h.Requirement.rank() {
			h.Requirement = req
		}
	}
	for _, h := range byID {
		res.Hits = append(res.Hits, *h)
	}
	sort.Slice(res.Hits, func(i, j int) bool { return res.Hits[i].FirstOffset < res.Hits[j].FirstOffset })
	res.MinYears = minYears(text, sections)
	return res
}

// patternMatches runs the paraphrase patterns line by line. A match is
// dropped when a dictionary term of the same skill already overlaps it.
func (e *Extractor) patternMatches(text string, lineStarts []int, picked []candidate) []candidate {
	if len(e.patterned) == 0 {
		return nil
	}
	var out []candidate
	for li, start := range lineStarts {
		end := len(text)
		if li+1 < len(lineStarts) {
			end = lineStarts[li+1] - 1
		}
		line := text[start:end]
		for _, s := range e.patterned {
			for _, re := range s.patterns {
				for _, loc := range re.FindAllStringIndex(line, -1) {
					a, b := start+loc[0], start+loc[1]
					dup := false
					for _, c := range picked {
						if c.t.skill == s && c.Start < b && c.End > a {
							dup = true
							break
						}
					}
					if !dup && !excluded(s, text, a, b) {
						out = append(out, candidate{Match: ahocorasick.Match{Start: a, End: b}, t: term{skill: s, kind: kindPattern}})
					}
				}
			}
		}
	}
	return out
}

func requirementFor(s Section) Requirement {
	switch s {
	case SectionRequired:
		return Required
	case SectionPreferred:
		return Preferred
	default:
		return Mentioned
	}
}

func excluded(s *Skill, text string, start, end int) bool {
	if len(s.exclude) == 0 {
		return false
	}
	lo, hi := max(0, start-40), min(len(text), end+40)
	window := text[lo:hi]
	for _, re := range s.exclude {
		for _, loc := range re.FindAllStringIndex(window, -1) {
			if lo+loc[0] < end && lo+loc[1] > start {
				return true
			}
		}
	}
	return false
}

func lineOffsets(text string) []int {
	offs := []int{0}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			offs = append(offs, i+1)
		}
	}
	return offs
}

var yearsRe = regexp.MustCompile(`(?i)\b(\d{1,2})\s*(?:\+|plus)?\s*(?:(?:-|–|to)\s*\d{1,2}\s*\+?\s*)?(?:years?|yrs?)\b`)

// minYears returns the smallest "N years" figure on requirement lines; when
// the posting has no recognizable requirement section, all lines count.
func minYears(text string, sections []Section) *int {
	lines := strings.Split(text, "\n")
	hasReq := false
	for _, s := range sections {
		if s == SectionRequired {
			hasReq = true
			break
		}
	}
	best := -1
	for i, l := range lines {
		if hasReq && sections[i] != SectionRequired {
			continue
		}
		if !hasReq && sections[i] == SectionOther {
			continue
		}
		for _, m := range yearsRe.FindAllStringSubmatch(l, -1) {
			n, _ := strconv.Atoi(m[1])
			if n > 0 && n <= 25 && (best < 0 || n < best) {
				best = n
			}
		}
	}
	if best < 0 {
		return nil
	}
	return &best
}
