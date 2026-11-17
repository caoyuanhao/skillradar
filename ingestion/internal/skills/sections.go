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
	{SectionOther, rx(`in it for you|^the impact you|itar|export control|security clearance|clearance requirements|additional requirements|physical requirements|work authori[sz]ation|visa|travel requirements`)},
	{SectionPreferred, rx(`preferred|nice[- ]to[- ]haves?|bonus|pluses|plus points|a plus|extra credit|desired|desirable|ways to stand out|stand out|good to have|ideally you|additional (qualifications|skills)|not required|great (if|to have)|would be (great|nice)|even better|bonus points|love to see|we'd love|not essential|sets you apart`)},
	{SectionRequired, rx(`qualifications?|requirements?|required|must[- ]haves?|what you('ll| will| can| should)? (bring|need|have)|what we('re| are) looking for|what we look for|who you are|about you|you (have|bring|are|should have|might be)|^you('ll| will)( also)? (have|need|bring)|your (background|experience|skills|profile|toolkit)|skills|experience|ideal candidate|to be successful|your story|what makes you|we('re| are) looking for|what it takes|competencies|knowledge`)},
	{SectionResponsibility, rx(`responsibilit|what you('ll| will)? (do|work on|be doing|own|build|achieve|accomplish)|the role|about the (role|position|job)|role overview|position overview|job (summary|overview|description)|in this role|your (impact|role|mission|day)|day[- ]to[- ]day|the opportunity|what the job involves|duties|the work|overview|what to expect|key outcomes`)},
	{SectionOther, rx(`^why\b|\bpay\b|benefits?|perks|compensation|salary|pay (range|transparency)|total rewards|what we offer|we offer|about|who we are|equal (opportunity|employment)|eeo|privacy|location|logistics|accommodation|how we('re| are) different|our (values|mission|culture|story)|why (join|you'll love|work)|life at|culture|diversity|inclusion|recruitment scams|interview|hiring process|application process|additional information|important notes|how to apply|#li-`)},
}

func rx(p string) *regexp.Regexp { return regexp.MustCompile(`(?i)` + p) }

var (
	// contentLead marks short lines that read like headings but are list
	// content ("Experience with SwiftUI"), so they never start a section.
	contentLead  = rx(`^(\d+\+?\s*(years?|yrs)|experience (with|in|using|building|developing|designing|operating|working|supporting|of)|hands[- ]on|familiar|knowledge (of|in)|working knowledge|proficien|exposure|understanding of|ability|strong|solid|deep|expertise|background in|track record|demonstrated|bachelor|master|ph\.?d|degree|fluency|comfort)`)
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
	if contentLead.MatchString(h) {
		return 0, false
	}
	// Short questions ("Why Acme?", "Who are you?") can be headings.
	question := strings.HasSuffix(h, "?") && strings.Count(h, " ") <= 4
	if len(h) < 3 || len(h) > 60 || strings.Count(h, " ") > 8 || (sentenceEnd.MatchString(h) && !question) {
		return 0, false
	}
	for _, r := range headingRules {
		if r.re.MatchString(h) {
			return r.section, true
		}
	}
	return 0, false
}

// IsHeading reports whether a line is a recognized section heading
// (standalone or leading an inline "Heading: content" line).
func IsHeading(line string) bool {
	l := strings.TrimSpace(line)
	if _, ok := classifyHeading(l); ok {
		return true
	}
	if m := inlineHead.FindStringSubmatch(l); m != nil {
		_, ok := classifyHeading(m[1])
		return ok
	}
	return false
}

// preferredCue downgrades a line inside a required block. Parenthesized
// asides ("degree (graduate level preferred)") are ignored, and "ideally"
// counts only at the start of a line: mid-sentence it qualifies one detail.
var (
	preferredCue  = rx(`\b(preferred|nice[- ]to[- ]have|a plus|is a plus|are a plus|bonus|desirable|advantageous|not required|not a requirement|helpful|beneficial|not essential|would (also )?be (very )?interested)\b`)
	ideallyLead   = rx(`^[-*•\s]*ideally\b`)
	parenthetical = regexp.MustCompile(`\([^()]*\)`)
	// requiredCue promotes requirement-style lines that appear under a
	// responsibilities or intro heading ("- 5+ years in SRE", "Proficiency
	// with Go"); many postings mix the two.
	requiredCue = rx(`^[-*•\s]*(\d+\+?\s*(years?|yrs)|experience (with|in|using|building|developing|designing|operating|working|supporting|of)|hands[- ]on experience|(strong|solid|deep|proven|demonstrated|extensive|practical) (experience|knowledge|understanding|background|proficiency|track record)|familiarity with|knowledge of|working knowledge|proficien|expertise (in|with)|background in|bachelor|master'?s|degree in|you have|you bring|must (have|possess))`)
	// trailingHead finds a heading glued to the end of a line by HTML
	// normalization: "... (Python, shell). Preferred Skills:".
	trailingHead = regexp.MustCompile(`[.!?)]\s+([A-Z][^.:!?]{2,40})[:：]\s*$`)
	// leadIn is a sentence that introduces a list ("While not essential, we
	// would be interested if you have any of the following:"). Too long to be
	// a heading, it still switches the section by its cues.
	leadIn       = regexp.MustCompile(`[:：]\s*$`)
	requiredLead = rx(`\byou (will |'ll )?(also )?(have|need|bring)\b|candidates? who (have|has|bring)|(must|should) have|the following (skills|qualifications|requirements)`)
	lastSentence = regexp.MustCompile(`^.*[.!?]\s+`)
)

func isPreferredLine(l string) bool {
	return ideallyLead.MatchString(l) || preferredCue.MatchString(parenthetical.ReplaceAllString(l, ""))
}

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
		body, tail := l, trailingHead.FindStringSubmatchIndex(l)
		if tail != nil {
			body = l[:tail[2]] // cues must not come from the glued heading
		}
		switch {
		case lineSec == SectionRequired && isPreferredLine(body):
			lineSec = SectionPreferred
		case (lineSec == SectionResponsibility || lineSec == SectionIntro) && requiredCue.MatchString(body):
			lineSec = SectionRequired
		}
		out[i] = lineSec
		if tail == nil && leadIn.MatchString(l) && !IsHeading(l) {
			last := lastSentence.ReplaceAllString(l, "") // the clause that introduces the list
			switch {
			case isPreferredLine(last):
				cur = SectionPreferred
			case requiredLead.MatchString(last):
				cur = SectionRequired
			}
		}
		if tail != nil {
			if s, ok := classifyHeading(l[tail[2]:tail[3]]); ok {
				cur = s
			}
		}
	}
	return out
}
