package connector

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

const AshbyBaseURL = "https://api.ashbyhq.com/posting-api/job-board"

// Ashby: https://developers.ashbyhq.com/docs/public-job-posting-api
// There is no public single-job endpoint, so GetJob scans the board.
// Unlisted postings (isListed=false) are skipped.
type Ashby struct {
	Client  *HTTPClient
	BaseURL string
}

func (a *Ashby) ATS() string { return "ashby" }

type ashbyJob struct {
	ID                 string            `json:"id"`
	Title              string            `json:"title"`
	Department         string            `json:"department"`
	Team               string            `json:"team"`
	Location           string            `json:"location"`
	SecondaryLocations []json.RawMessage `json:"secondaryLocations"`
	PublishedAt        string            `json:"publishedAt"`
	JobURL             string            `json:"jobUrl"`
	DescriptionHTML    string            `json:"descriptionHtml"`
	IsListed           *bool             `json:"isListed"`
}

func (j ashbyJob) toJob() Job {
	locs := []string{}
	if j.Location != "" {
		locs = append(locs, j.Location)
	}
	for _, raw := range j.SecondaryLocations {
		var s struct {
			Location string `json:"location"`
		}
		if json.Unmarshal(raw, &s) == nil && s.Location != "" {
			locs = append(locs, s.Location)
		}
	}
	dept := j.Department
	if j.Team != "" && j.Team != dept {
		dept = strings.Trim(dept+" / "+j.Team, " /")
	}
	return Job{
		ExternalID:      j.ID,
		Title:           strings.TrimSpace(j.Title),
		Location:        strings.Join(locs, "; "),
		Department:      dept,
		URL:             j.JobURL,
		DescriptionHTML: j.DescriptionHTML,
		PublishedAt:     parseTime(j.PublishedAt),
	}
}

func (a *Ashby) ListJobs(ctx context.Context, board string) ([]Job, error) {
	var resp struct {
		Jobs []ashbyJob `json:"jobs"`
	}
	u := fmt.Sprintf("%s/%s", a.BaseURL, url.PathEscape(board))
	if err := a.Client.GetJSON(ctx, u, &resp); err != nil {
		return nil, err
	}
	out := make([]Job, 0, len(resp.Jobs))
	for _, j := range resp.Jobs {
		if j.IsListed != nil && !*j.IsListed {
			continue
		}
		out = append(out, j.toJob())
	}
	return out, nil
}

func (a *Ashby) GetJob(ctx context.Context, board, id string) (*Job, error) {
	jobs, err := a.ListJobs(ctx, board)
	if err != nil {
		return nil, err
	}
	for i := range jobs {
		if jobs[i].ExternalID == id {
			return &jobs[i], nil
		}
	}
	return nil, fmt.Errorf("ashby %s/%s: %w", board, id, ErrNotFound)
}
