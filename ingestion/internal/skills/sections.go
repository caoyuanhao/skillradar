package skills

import (
	"regexp"
	"strings"
)

// Section is the part of a job description a line belongs to.
type Section int

const (
	SectionIntro          Section = iota // before any recognized heading
	SectionResponsibility                // what you'll do
	SectionRequired                      // requirements / qualifications
	SectionPreferred                     // nice to have / preferred
	SectionOther                         // about us, benefits, legal, ...
)

func (s Section) String() string {
	return [...]string{"intro", "responsibility", "required", "preferred", "other"}[s]
}

// Heading patterns, derived from the most frequent heading lines in the
// first 90k ingested postings. Order matters: specific before generic
// (e.g. "preferred qualifications" before "qualifications",
// "ITAR requirements" before "requirements").
var headingRules = []struct {
	section Section
	re      *regexp.Regexp
}{
	{SectionOther, rx(`itar|export control|security clearance|clearance requirements|additional requirements|physical requirements|work authori[sz]ation|visa|travel requirements`)},
	{SectionPreferred, rx(`preferred|nice[- ]to[- ]haves?|bonus|pluses|plus points|a plus|extra credit|desired|desirable|ways to stand out|stand out|good to have|ideally you|additional (qualifications|skills)|not required`)},
	{SectionRequired, rx(`qualifications?|requirements?|required|must[- ]haves?|what you('ll| will)? (bring|need|have)|what we('re| are) looking for|who you are|about you|you (have|bring|are|should have|will need|might be)|your (background|experience|skills|profile|toolkit)|skills|experience|ideal candidate|to be successful|we('re| are) looking for|what it takes|competencies|knowledge`)},
	{SectionResponsibility, rx(`responsibilit|what you('ll| will)? (do|work on|be doing|own|build|achieve|accomplish)|the role|about the (role|position|job)|role overview|position overview|job (summary|overview|description)|in this role|your (impact|role|mission|day)|day[- ]to[- ]day|the opportunity|what the job involves|duties|the work|overview|what to expect|key outcomes`)},
	{SectionOther, rx(`benefits?|perks|compensation|salary|pay (range|transparency)|total rewards|what we offer|we offer|about|who we are|equal (opportunity|employment)|eeo|privacy|location|logistics|accommodation|how we('re| are) different|our (values|mission|culture|story)|why (join|you'll love|work)|life at|culture|diversity|inclusion|recruitment scams|interview|hiring process|application process|additional information|important notes|how to apply|#li-`)},
}

func rx(p string) *regexp.Regexp { return regexp.MustCompile(`(?i)` + p) }

var (
	headingPunct = regexp.MustCompile(`^[\s\-–—*#•|]+|[\s:：\-–—*|]+$`)
	inlineHead   = regexp.MustCompile(`^([^:：.]{3,45})[:：]\s*\S`)
	sentenceEnd  = regexp.MustCompile(`[.!?]$`)
)

// classifyHeading returns the section a heading line starts, or ok=false if
// the line is not a heading.
func classifyHeading(line string) (Section, bool) {
	// List items are content, never headings. Check before stripping the
	// leading punctuation, which would remove the "- " marker.
	if strings.HasPrefix(strings.TrimSpace(line), "- ") {
		return 0, false
	}
	h := strings.ReplaceAll(line, "’", "'")
	h = headingPunct.ReplaceAllString(h, "")
	if len(h) < 3 || len(h) > 60 || strings.Count(h, " ") > 8 || sentenceEnd.MatchString(h) {
		return 0, false
	}
	for _, r := range headingRules {
		if r.re.MatchString(h) {
			return r.section, true
		}
	}
	return 0, false
}

var preferredCue = rx(`\b(preferred|nice[- ]to[- ]have|a plus|is a plus|are a plus|bonus|ideally|desirable|advantageous|not required|not a requirement|helpful|beneficial)\b`)

// LineSections assigns a section to every line of normalized JD text.
// Headings may stand alone ("Requirements") or lead a line
// ("Requirements: 3+ years of Go"). Inside a required block, a line with a
// "nice to have"-style cue is treated as preferred.
func LineSections(text string) []Section {
	lines := strings.Split(text, "\n")
	out := make([]Section, len(lines))
	cur := SectionIntro
	for i, l := range lines {
		l = strings.TrimSpace(l)
		if s, ok := classifyHeading(l); ok {
			cur = s
			out[i] = s
			continue
		}
		lineSec := cur
		if m := inlineHead.FindStringSubmatch(l); m != nil {
			if s, ok := classifyHeading(m[1]); ok {
				lineSec = s
				cur = s
			}
		}
		if lineSec == SectionRequired && preferredCue.MatchString(l) {
			lineSec = SectionPreferred
		}
		out[i] = lineSec
	}
	return out
}
