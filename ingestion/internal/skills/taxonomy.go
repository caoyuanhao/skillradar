// Package skills loads the skill taxonomy and extracts skill mentions from
// job descriptions: dictionary matching (Aho-Corasick), word boundaries,
// exclusion rules, context checks for ambiguous words, and section-aware
// requirement levels (required / preferred / mentioned).
package skills

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Skill is one taxonomy entry (see data/skills/taxonomy.yaml for the format).
type Skill struct {
	ID       string   `yaml:"id"`
	Name     string   `yaml:"name"`
	Category string   `yaml:"cat"`
	Parent   string   `yaml:"parent"`
	Aliases  []string `yaml:"aliases"` // case-insensitive
	Case     []string `yaml:"case"`    // case-sensitive
	Ctx      []string `yaml:"ctx"`     // case-sensitive + needs a nearby skill
	Exclude  []string `yaml:"exclude"` // regexes that cancel overlapping matches
	// Patterns are case-insensitive regexes for paraphrases a fixed term
	// cannot cover ("design scalable distributed systems" -> system design).
	// They match within one line and never displace dictionary matches.
	Patterns []string `yaml:"patterns"`

	exclude  []*regexp.Regexp
	patterns []*regexp.Regexp
}

// EngineRevision changes whenever matching or section detection changes in a
// way that alters results, so stored extractions are recomputed. Bump it
// together with such changes.
const EngineRevision = "patterns-1"

type Taxonomy struct {
	Categories map[string]string `yaml:"categories"`
	Skills     []Skill           `yaml:"skills"`

	// Version identifies the file content plus EngineRevision; extraction
	// results record it so a taxonomy or engine change triggers re-extraction.
	Version string `yaml:"-"`
	byID    map[string]*Skill
}

func LoadTaxonomy(path string) (*Taxonomy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseTaxonomy(data)
}

func ParseTaxonomy(data []byte) (*Taxonomy, error) {
	var t Taxonomy
	if err := yaml.Unmarshal(data, &t); err != nil {
		return nil, fmt.Errorf("taxonomy: %w", err)
	}
	sum := sha256.Sum256(append([]byte(EngineRevision+"\n"), data...))
	t.Version = hex.EncodeToString(sum[:])[:12]
	if err := t.validate(); err != nil {
		return nil, err
	}
	return &t, nil
}

func (t *Taxonomy) Get(id string) (*Skill, bool) {
	s, ok := t.byID[id]
	return s, ok
}

// validate enforces the invariants the matcher relies on. Every problem is
// reported at once so the file can be fixed in one pass.
func (t *Taxonomy) validate() error {
	var errs []string
	t.byID = make(map[string]*Skill, len(t.Skills))
	slug := regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

	for i := range t.Skills {
		s := &t.Skills[i]
		switch {
		case !slug.MatchString(s.ID):
			errs = append(errs, fmt.Sprintf("skill %q: id must be a lowercase slug", s.ID))
		case t.byID[s.ID] != nil:
			errs = append(errs, fmt.Sprintf("skill %q: duplicate id", s.ID))
		}
		if strings.TrimSpace(s.Name) == "" {
			errs = append(errs, fmt.Sprintf("skill %q: name is required", s.ID))
		}
		if _, ok := t.Categories[s.Category]; !ok {
			errs = append(errs, fmt.Sprintf("skill %q: unknown category %q", s.ID, s.Category))
		}
		for _, ex := range s.Exclude {
			re, err := regexp.Compile(ex)
			if err != nil {
				errs = append(errs, fmt.Sprintf("skill %q: bad exclude regex %q: %v", s.ID, ex, err))
				continue
			}
			s.exclude = append(s.exclude, re)
		}
		for _, p := range s.Patterns {
			re, err := regexp.Compile(`(?i)` + p)
			if err != nil {
				errs = append(errs, fmt.Sprintf("skill %q: bad pattern %q: %v", s.ID, p, err))
				continue
			}
			s.patterns = append(s.patterns, re)
		}
		t.byID[s.ID] = s
	}

	for i := range t.Skills {
		s := &t.Skills[i]
		if s.Parent == "" {
			continue
		}
		if _, ok := t.byID[s.Parent]; !ok {
			errs = append(errs, fmt.Sprintf("skill %q: unknown parent %q", s.ID, s.Parent))
			continue
		}
		// cycle check: walk up at most len(skills) steps
		seen := map[string]bool{s.ID: true}
		for p := s.Parent; p != ""; p = t.byID[p].Parent {
			if seen[p] {
				errs = append(errs, fmt.Sprintf("skill %q: parent cycle via %q", s.ID, p))
				break
			}
			seen[p] = true
			if t.byID[p] == nil {
				break
			}
		}
	}

	// Term ownership: one term -> one skill, otherwise a match is ambiguous.
	owner := map[string]string{} // key: "i:" + lower(term) or "s:" + term
	claim := func(key, id string) {
		if prev, ok := owner[key]; ok && prev != id {
			errs = append(errs, fmt.Sprintf("term %q is claimed by both %q and %q", key[2:], prev, id))
			return
		}
		owner[key] = id
	}
	for _, s := range t.Skills {
		for _, term := range s.insensitiveTerms() {
			claim("i:"+term, s.ID)
		}
		for _, term := range append(append([]string{}, s.Case...), s.Ctx...) {
			claim("s:"+term, s.ID)
		}
	}
	// A case-insensitive term would always fire wherever a case-sensitive
	// term of another skill matches, which defeats the point of the latter.
	for key, id := range owner {
		if strings.HasPrefix(key, "s:") {
			if other, ok := owner["i:"+strings.ToLower(key[2:])]; ok && other != id {
				errs = append(errs, fmt.Sprintf("term %q (case-sensitive, %q) collides with case-insensitive term of %q", key[2:], id, other))
			}
		}
	}

	if len(errs) > 0 {
		sort.Strings(errs)
		return errors.New("taxonomy invalid:\n  " + strings.Join(errs, "\n  "))
	}
	return nil
}

// FindPattern returns the location of the first paraphrase-pattern match in
// text, or nil.
func (s *Skill) FindPattern(text string) []int {
	for _, re := range s.patterns {
		if loc := re.FindStringIndex(text); loc != nil {
			return loc
		}
	}
	return nil
}

// insensitiveTerms returns the lower-cased terms matched case-insensitively:
// aliases, plus the display name unless the name is case-sensitive/ambiguous.
func (s Skill) insensitiveTerms() []string {
	special := map[string]bool{}
	for _, t := range s.Case {
		special[strings.ToLower(t)] = true
	}
	for _, t := range s.Ctx {
		special[strings.ToLower(t)] = true
	}
	var out []string
	seen := map[string]bool{}
	add := func(t string) {
		t = strings.ToLower(strings.TrimSpace(t))
		if t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	if !special[strings.ToLower(s.Name)] {
		add(s.Name)
	}
	for _, a := range s.Aliases {
		add(a)
	}
	return out
}
