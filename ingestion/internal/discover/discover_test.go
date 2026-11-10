package discover

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		url, ats, token string
		ok              bool
	}{
		{"https://job-boards.greenhouse.io/stripe/jobs/123", "greenhouse", "stripe", true},
		{"https://boards.greenhouse.io/figma/jobs/9?gh_src=x", "greenhouse", "figma", true},
		{"https://job-boards.eu.greenhouse.io/wayve/jobs/1", "greenhouse", "wayve", true},
		{"https://boards.greenhouse.io/embed/job_app?for=anduril&token=1", "greenhouse", "anduril", true},
		{"https://jobs.lever.co/palantir/0c1d-uuid?lever-source=x", "lever", "palantir", true},
		{"https://jobs.eu.lever.co/mistral/abc", "lever", "mistral", true},
		{"https://jobs.ashbyhq.com/Lambda%20Labs/uuid/application", "ashby", "Lambda Labs", true},
		{"https://jobs.ashbyhq.com/openai", "ashby", "openai", true},
		{"https://centific.wd1.myworkdayjobs.com/x/job/y", "", "", false},
		{"https://boards.greenhouse.io/embed/job_app", "", "", false},
		{"https://jobs.lever.co/", "", "", false},
		{"not a url", "", "", false},
	}
	for _, c := range cases {
		ats, tok, ok := Parse(c.url)
		if ok != c.ok || ats != c.ats || tok != c.token {
			t.Errorf("Parse(%q) = %q %q %v, want %q %q %v", c.url, ats, tok, ok, c.ats, c.token, c.ok)
		}
	}
}

func TestAggregate(t *testing.T) {
	got := Aggregate([]Listing{
		{CompanyName: "Stripe", URL: "https://job-boards.greenhouse.io/stripe/jobs/1", Active: true},
		{CompanyName: "Stripe", URL: "https://boards.greenhouse.io/Stripe/jobs/2"},
		{CompanyName: "Stripe Inc", URL: "https://job-boards.greenhouse.io/stripe/jobs/3"},
		{CompanyName: "Ramp", URL: "https://jobs.ashbyhq.com/ramp/x", Active: true},
		{CompanyName: "Workday Co", URL: "https://x.wd1.myworkdayjobs.com/a"},
	})
	if len(got) != 2 {
		t.Fatalf("got %d boards: %+v", len(got), got)
	}
	s := got[0]
	if s.Key() != "greenhouse/stripe" || s.Token != "stripe" || s.Name != "Stripe" || s.Listings != 3 || s.Active != 1 {
		t.Errorf("stripe board = %+v", s)
	}
	if got[1].Key() != "ashby/ramp" {
		t.Errorf("second = %+v", got[1])
	}
}

func TestNormalizeName(t *testing.T) {
	pairs := [][2]string{
		{"Scale AI", "scale ai"},
		{"Anduril Industries", "Anduril"},
		{"Toast, Inc.", "Toast"},
		{"Lambda Labs", "Lambda"},
	}
	for _, p := range pairs {
		if NormalizeName(p[0]) != NormalizeName(p[1]) {
			t.Errorf("%q and %q should match (%q vs %q)", p[0], p[1], NormalizeName(p[0]), NormalizeName(p[1]))
		}
	}
	if NormalizeName("Co") != "co" { // short names are not stripped to nothing
		t.Errorf("NormalizeName(Co) = %q", NormalizeName("Co"))
	}
}
