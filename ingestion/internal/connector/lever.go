package connector

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"strings"
	"time"
)

const LeverBaseURL = "https://api.lever.co/v0/postings"

// Lever: https://github.com/lever/postings-api
// The description is split across description, lists[] (titled sections of
// <li> items) and additional; they are stitched back into one HTML document.
type Lever struct {
	Client  *HTTPClient
	BaseURL string
}

func (l *Lever) ATS() string { return "lever" }

type leverPosting struct {
	ID          string `json:"id"`
	Text        string `json:"text"`
	HostedURL   string `json:"hostedUrl"`
	Description string `json:"description"`
	Additional  string `json:"additional"`
	CreatedAt   int64  `json:"createdAt"` // epoch millis
	Lists       []struct {
		Text    string `json:"text"`
		Content string `json:"content"`
	} `json:"lists"`
	Categories struct {
		Location     string   `json:"location"`
		AllLocations []string `json:"allLocations"`
		Team         string   `json:"team"`
		Department   string   `json:"department"`
	} `json:"categories"`
}

func (p leverPosting) toJob() Job {
	var b strings.Builder
	b.WriteString(p.Description)
	for _, l := range p.Lists {
		fmt.Fprintf(&b, "<h3>%s</h3><ul>%s</ul>", html.EscapeString(l.Text), l.Content)
	}
	b.WriteString(p.Additional)

	loc := p.Categories.Location
	if len(p.Categories.AllLocations) > 1 {
		loc = strings.Join(p.Categories.AllLocations, "; ")
	}
	dept := p.Categories.Department
	if p.Categories.Team != "" && p.Categories.Team != dept {
		dept = strings.Trim(dept+" / "+p.Categories.Team, " /")
	}

	var published *time.Time
	if p.CreatedAt > 0 {
		t := time.UnixMilli(p.CreatedAt).UTC()
		published = &t
	}
	return Job{
		ExternalID:      p.ID,
		Title:           strings.TrimSpace(p.Text),
		Location:        strings.TrimSpace(loc),
		Department:      dept,
		URL:             p.HostedURL,
		DescriptionHTML: b.String(),
		PublishedAt:     published,
	}
}

func (l *Lever) ListJobs(ctx context.Context, company string) ([]Job, error) {
	var postings []leverPosting
	u := fmt.Sprintf("%s/%s?mode=json", l.BaseURL, url.PathEscape(company))
	if err := l.Client.GetJSON(ctx, u, &postings); err != nil {
		return nil, err
	}
	out := make([]Job, 0, len(postings))
	for _, p := range postings {
		out = append(out, p.toJob())
	}
	return out, nil
}

func (l *Lever) GetJob(ctx context.Context, company, id string) (*Job, error) {
	var p leverPosting
	u := fmt.Sprintf("%s/%s/%s?mode=json", l.BaseURL, url.PathEscape(company), url.PathEscape(id))
	if err := l.Client.GetJSON(ctx, u, &p); err != nil {
		return nil, err
	}
	job := p.toJob()
	return &job, nil
}
