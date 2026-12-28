// Package connector fetches job postings from public ATS job-board APIs.
// Each ATS gets an adapter that maps its JSON shape onto Job.
package connector

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound means the board or the job does not exist (HTTP 404).
var ErrNotFound = errors.New("not found")

// Job is one posting as returned by an ATS, before normalization.
type Job struct {
	ExternalID      string
	Title           string
	Location        string
	Department      string
	URL             string
	DescriptionHTML string // raw (unescaped) HTML
	PublishedAt     *time.Time
	UpdatedAt       *time.Time
}

// Connector is implemented once per ATS (adapter pattern).
type Connector interface {
	ATS() string
	// ListJobs returns every job currently listed on the board.
	ListJobs(ctx context.Context, boardToken string) ([]Job, error)
	// GetJob fetches one job. ErrNotFound closes the job at once, so it is
	// returned only when the ATS shows that this job is gone; an answer that
	// leaves it open (e.g. an empty board) is any other error.
	GetJob(ctx context.Context, boardToken, externalID string) (*Job, error)
}

// Counter is optionally implemented by connectors that can count a board's
// jobs more cheaply than ListJobs.
type Counter interface {
	CountJobs(ctx context.Context, boardToken string) (int, error)
}

// CountJobs uses Counter when available and falls back to ListJobs.
func CountJobs(ctx context.Context, c Connector, boardToken string) (int, error) {
	if cn, ok := c.(Counter); ok {
		return cn.CountJobs(ctx, boardToken)
	}
	jobs, err := c.ListJobs(ctx, boardToken)
	return len(jobs), err
}

// Registry maps an ATS name ("greenhouse", "lever", "ashby") to its connector.
type Registry map[string]Connector

func NewRegistry(conns ...Connector) Registry {
	r := make(Registry, len(conns))
	for _, c := range conns {
		r[c.ATS()] = c
	}
	return r
}

func (r Registry) Get(ats string) (Connector, error) {
	c, ok := r[ats]
	if !ok {
		return nil, fmt.Errorf("no connector for ATS %q", ats)
	}
	return c, nil
}

// Default returns the production connectors sharing one rate-limited client.
func Default(client *HTTPClient) Registry {
	return NewRegistry(
		&Greenhouse{Client: client, BaseURL: GreenhouseBaseURL},
		&Lever{Client: client, BaseURL: LeverBaseURL},
		&Ashby{Client: client, BaseURL: AshbyBaseURL},
	)
}

func parseTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	t = t.UTC()
	return &t
}
