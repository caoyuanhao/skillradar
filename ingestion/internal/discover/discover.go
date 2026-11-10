// Package discover finds candidate company boards in public job-listing
// datasets (e.g. the SimplifyJobs internship lists) by recognizing ATS URLs,
// then keeps the boards that currently have postings.
package discover

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Listing is the subset of a listings.json entry we use.
type Listing struct {
	CompanyName string `json:"company_name"`
	URL         string `json:"url"`
	Active      bool   `json:"active"`
}

// Board is a candidate (ats, token) with evidence from the listings.
type Board struct {
	ATS      string
	Token    string
	Name     string // most frequent company name seen with this board
	Listings int    // how many listings pointed at it
	Active   int    // how many of those were still active
}

func (b Board) Key() string { return b.ATS + "/" + strings.ToLower(b.Token) }

var (
	ghPath    = regexp.MustCompile(`(?i)^(?:boards|job-boards)(?:\.eu)?\.greenhouse\.io$`)
	leverHost = regexp.MustCompile(`(?i)^jobs(?:\.eu)?\.lever\.co$`)
	ashbyHost = regexp.MustCompile(`(?i)^jobs\.ashbyhq\.com$`)
	tokenRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.\- ]{0,80}$`)
)

// Parse recognizes a public board URL and returns (ats, token).
//
//	https://job-boards.greenhouse.io/stripe/jobs/123        -> greenhouse, stripe
//	https://boards.greenhouse.io/embed/job_app?for=figma    -> greenhouse, figma
//	https://jobs.lever.co/palantir/uuid                     -> lever, palantir
//	https://jobs.ashbyhq.com/Lambda%20Labs/uuid             -> ashby, Lambda Labs
func Parse(raw string) (ats, token string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", "", false
	}
	host := strings.ToLower(u.Hostname())
	segs := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
	first := ""
	if len(segs) > 0 {
		first, _ = url.PathUnescape(segs[0])
	}

	switch {
	case ghPath.MatchString(host):
		ats = "greenhouse"
		token = first
		if strings.EqualFold(first, "embed") || first == "" {
			token = u.Query().Get("for")
		}
	case leverHost.MatchString(host):
		ats, token = "lever", first
	case ashbyHost.MatchString(host):
		ats, token = "ashby", first
	default:
		return "", "", false
	}
	if !tokenRe.MatchString(token) || reserved[strings.ToLower(token)] {
		return "", "", false
	}
	return ats, token, true
}

var reserved = map[string]bool{"embed": true, "jobs": true, "job_app": true, "api": true, "v1": true}

// Aggregate groups listings by board. Tokens are matched case-insensitively;
// the most frequent spelling and company name win.
func Aggregate(listings []Listing) []Board {
	type acc struct {
		Board
		names  map[string]int
		tokens map[string]int
	}
	byKey := map[string]*acc{}
	for _, l := range listings {
		ats, tok, ok := Parse(l.URL)
		if !ok {
			continue
		}
		k := ats + "/" + strings.ToLower(tok)
		a := byKey[k]
		if a == nil {
			a = &acc{Board: Board{ATS: ats}, names: map[string]int{}, tokens: map[string]int{}}
			byKey[k] = a
		}
		a.Listings++
		if l.Active {
			a.Active++
		}
		a.tokens[tok]++
		if n := strings.TrimSpace(l.CompanyName); n != "" {
			a.names[n]++
		}
	}
	out := make([]Board, 0, len(byKey))
	for _, a := range byKey {
		a.Token = mostCommon(a.tokens)
		a.Name = mostCommon(a.names)
		if a.Name == "" {
			a.Name = a.Token
		}
		out = append(out, a.Board)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Listings != out[j].Listings {
			return out[i].Listings > out[j].Listings
		}
		return out[i].Key() < out[j].Key()
	})
	return out
}

func mostCommon(m map[string]int) string {
	best, n := "", -1
	for k, v := range m {
		if v > n || (v == n && k < best) {
			best, n = k, v
		}
	}
	return best
}

// NormalizeName is used to spot the same company on two ATS boards
// ("Scale AI" vs "scale ai", "Anduril Industries" vs "Anduril").
func NormalizeName(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	n := b.String()
	for _, suf := range []string{"incorporated", "technologies", "technology", "industries", "labs", "inc", "llc", "corp", "co"} {
		if strings.HasSuffix(n, suf) && len(n) > len(suf)+2 {
			return strings.TrimSuffix(n, suf)
		}
	}
	return n
}
