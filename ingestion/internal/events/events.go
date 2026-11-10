// Package events defines the messages ingestion publishes to Kafka.
package events

import (
	"encoding/json"
	"time"
)

// TopicJobsChanged carries job lifecycle events, keyed by job ID so all
// events of one job land in one partition (per-job ordering).
const TopicJobsChanged = "jobs.changed"

const (
	JobCreated  = "job.created"
	JobUpdated  = "job.updated"
	JobClosed   = "job.closed"
	JobReopened = "job.reopened"
)

// Envelope is the wire format shared by every SkillRadar event.
type Envelope struct {
	EventID    string          `json:"event_id"`
	Type       string          `json:"type"`
	Version    int             `json:"version"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
}

// JobPayload is the payload of every job.* event (schema version 1).
type JobPayload struct {
	JobID          int64  `json:"job_id"`
	CompanyID      int64  `json:"company_id"`
	Company        string `json:"company"`
	ATS            string `json:"ats"`
	ExternalID     string `json:"external_id"`
	Title          string `json:"title"`
	Location       string `json:"location"`
	URL            string `json:"url"`
	Status         string `json:"status"`
	Version        int    `json:"version"`
	ContentHash    string `json:"content_hash"`
	ContentChanged bool   `json:"content_changed"`
}
