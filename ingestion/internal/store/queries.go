package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type JobSummary struct {
	ID             int64      `json:"id"`
	CompanyID      int64      `json:"company_id"`
	Company        string     `json:"company"`
	ExternalID     string     `json:"external_id"`
	Title          string     `json:"title"`
	Location       string     `json:"location"`
	Department     string     `json:"department"`
	URL            string     `json:"url"`
	Status         string     `json:"status"`
	CurrentVersion int        `json:"current_version"`
	FirstSeenAt    time.Time  `json:"first_seen_at"`
	LastSeenAt     time.Time  `json:"last_seen_at"`
	ClosedAt       *time.Time `json:"closed_at"`
}

type JobDetail struct {
	JobSummary
	DescriptionText string `json:"description_text"`
}

type Version struct {
	VersionNo       int       `json:"version_no"`
	ContentHash     string    `json:"content_hash"`
	Title           string    `json:"title"`
	Location        string    `json:"location"`
	DescriptionText string    `json:"description_text"`
	CapturedAt      time.Time `json:"captured_at"`
}

type JobFilter struct {
	CompanyID int64
	Status    string
	Query     string // case-insensitive substring of the title
	Limit     int
	Offset    int
}

const jobCols = `j.id, j.company_id, c.name, j.external_id, j.title, j.location, j.department, j.url,
	j.status, j.current_version, j.first_seen_at, j.last_seen_at, j.closed_at`

func scanJob(r pgx.Row, extra ...any) (JobSummary, error) {
	var j JobSummary
	dest := []any{&j.ID, &j.CompanyID, &j.Company, &j.ExternalID, &j.Title, &j.Location, &j.Department,
		&j.URL, &j.Status, &j.CurrentVersion, &j.FirstSeenAt, &j.LastSeenAt, &j.ClosedAt}
	return j, r.Scan(append(dest, extra...)...)
}

func (s *Store) ListJobs(ctx context.Context, f JobFilter) ([]JobSummary, int, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if f.CompanyID > 0 {
		add("j.company_id = ?", f.CompanyID)
	}
	if f.Status != "" {
		add("j.status = ?", strings.ToUpper(f.Status))
	}
	if f.Query != "" {
		add("j.title ILIKE ?", "%"+escapeLike(f.Query)+"%")
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM ingestion.jobs j`+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := s.pool.Query(ctx, `SELECT `+jobCols+` FROM ingestion.jobs j
		JOIN ingestion.companies c ON c.id = j.company_id`+cond+`
		ORDER BY j.first_seen_at DESC, j.id DESC LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	jobs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (JobSummary, error) { return scanJob(r) })
	return jobs, total, err
}

func (s *Store) GetJob(ctx context.Context, id int64) (JobDetail, error) {
	var d JobDetail
	j, err := scanJob(s.pool.QueryRow(ctx, `SELECT `+jobCols+`, v.description_text
		FROM ingestion.jobs j JOIN ingestion.companies c ON c.id = j.company_id
		JOIN ingestion.job_versions v ON v.job_id = j.id AND v.version_no = j.current_version
		WHERE j.id = $1`, id), &d.DescriptionText)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	d.JobSummary = j
	return d, err
}

// JobRef returns what is needed to re-fetch one job from its ATS.
func (s *Store) JobRef(ctx context.Context, id int64) (Company, string, error) {
	var c Company
	var ext string
	err := s.pool.QueryRow(ctx, `SELECT c.id, c.name, c.ats, c.board_token, j.external_id
		FROM ingestion.jobs j JOIN ingestion.companies c ON c.id = j.company_id WHERE j.id = $1`, id).
		Scan(&c.ID, &c.Name, &c.ATS, &c.BoardToken, &ext)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, "", ErrNotFound
	}
	return c, ext, err
}

func (s *Store) ListVersions(ctx context.Context, jobID int64) ([]Version, error) {
	rows, err := s.pool.Query(ctx, `SELECT version_no, content_hash, title, location, description_text, captured_at
		FROM ingestion.job_versions WHERE job_id = $1 ORDER BY version_no`, jobID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Version, error) {
		var v Version
		err := r.Scan(&v.VersionNo, &v.ContentHash, &v.Title, &v.Location, &v.DescriptionText, &v.CapturedAt)
		return v, err
	})
}

type Stats struct {
	Companies        int        `json:"companies"`
	CompaniesFailing int        `json:"companies_failing"`
	OpenJobs         int        `json:"open_jobs"`
	ClosedJobs       int        `json:"closed_jobs"`
	Versions         int        `json:"versions"`
	OutboxPending    int        `json:"outbox_pending"`
	LastSyncAt       *time.Time `json:"last_sync_at"`
}

func (s *Store) Stats(ctx context.Context) (Stats, error) {
	var st Stats
	err := s.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM ingestion.companies),
		(SELECT count(*) FROM ingestion.companies WHERE consecutive_failures > 0),
		(SELECT count(*) FROM ingestion.jobs WHERE status = 'OPEN'),
		(SELECT count(*) FROM ingestion.jobs WHERE status = 'CLOSED'),
		(SELECT count(*) FROM ingestion.job_versions),
		(SELECT count(*) FROM ingestion.outbox WHERE published_at IS NULL),
		(SELECT max(last_synced_at) FROM ingestion.companies)`).
		Scan(&st.Companies, &st.CompaniesFailing, &st.OpenJobs, &st.ClosedJobs, &st.Versions, &st.OutboxPending, &st.LastSyncAt)
	return st, err
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
