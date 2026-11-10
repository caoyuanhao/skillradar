package connector

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"
)

const GreenhouseBaseURL = "https://boards-api.greenhouse.io/v1/boards"

// Greenhouse: https://developers.greenhouse.io/job-board.html
// The list endpoint with content=true returns full descriptions, whose HTML
// is entity-escaped ("&lt;p&gt;") and must be unescaped once.
type Greenhouse struct {
	Client  *HTTPClient
	BaseURL string
}

func (g *Greenhouse) ATS() string { return "greenhouse" }

type ghJob struct {
	ID             int64  `json:"id"`
	Title          string `json:"title"`
	UpdatedAt      string `json:"updated_at"`
	FirstPublished string `json:"first_published"`
	AbsoluteURL    string `json:"absolute_url"`
	Content        string `json:"content"`
	Location       struct {
		Name string `json:"name"`
	} `json:"location"`
	Departments []struct {
		Name string `json:"name"`
	} `json:"departments"`
}

func (j ghJob) toJob() Job {
	depts := make([]string, 0, len(j.Departments))
	for _, d := range j.Departments {
		if d.Name != "" {
			depts = append(depts, d.Name)
		}
	}
	return Job{
		ExternalID:      strconv.FormatInt(j.ID, 10),
		Title:           strings.TrimSpace(j.Title),
		Location:        strings.TrimSpace(j.Location.Name),
		Department:      strings.Join(depts, ", "),
		URL:             j.AbsoluteURL,
		DescriptionHTML: html.UnescapeString(j.Content),
		PublishedAt:     parseTime(j.FirstPublished),
		UpdatedAt:       parseTime(j.UpdatedAt),
	}
}

func (g *Greenhouse) ListJobs(ctx context.Context, board string) ([]Job, error) {
	var resp struct {
		Jobs []ghJob `json:"jobs"`
	}
	u := fmt.Sprintf("%s/%s/jobs?content=true", g.BaseURL, url.PathEscape(board))
	if err := g.Client.GetJSON(ctx, u, &resp); err != nil {
		return nil, err
	}
	out := make([]Job, 0, len(resp.Jobs))
	for _, j := range resp.Jobs {
		out = append(out, j.toJob())
	}
	return out, nil
}

// CountJobs is a light check (no descriptions) used when vetting new boards.
func (g *Greenhouse) CountJobs(ctx context.Context, board string) (int, error) {
	var resp struct {
		Jobs []struct {
			ID int64 `json:"id"`
		} `json:"jobs"`
	}
	u := fmt.Sprintf("%s/%s/jobs", g.BaseURL, url.PathEscape(board))
	if err := g.Client.GetJSON(ctx, u, &resp); err != nil {
		return 0, err
	}
	return len(resp.Jobs), nil
}

func (g *Greenhouse) GetJob(ctx context.Context, board, id string) (*Job, error) {
	var j ghJob
	u := fmt.Sprintf("%s/%s/jobs/%s", g.BaseURL, url.PathEscape(board), url.PathEscape(id))
	if err := g.Client.GetJSON(ctx, u, &j); err != nil {
		return nil, err
	}
	job := j.toJob()
	return &job, nil
}
