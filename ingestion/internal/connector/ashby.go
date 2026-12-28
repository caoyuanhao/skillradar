package connector

import (
	"context"
	"encoding/json"
	"errors"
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

// GetJob calls a job gone only when the board lists others but not this one.
// A board that is empty or missing says nothing about a single job: a full
// sync guards against such answers (diff.Options.EmptyGuard, several 404s in
// a row), while a refresh closes the job at once, so they are other errors
// here and closing is left to the scheduled syncs.
func (a *Ashby) GetJob(ctx context.Context, board, id string) (*Job, error) {
	jobs, err := a.ListJobs(ctx, board)
	if errors.Is(err, ErrNotFound) {
		// %v, not %w: the board is missing, which must not read as "job gone".
		return nil, fmt.Errorf("job state unknown, the whole board is missing: %v", err)
	}
	if err != nil {
		return nil, err
	}
	if len(jobs) == 0 {
		return nil, errors.New("job state unknown, the board lists no jobs at all")
	}
	for i := range jobs {
		if jobs[i].ExternalID == id {
			return &jobs[i], nil
		}
	}
	return nil, fmt.Errorf("ashby %s/%s: %w", board, id, ErrNotFound)
}
