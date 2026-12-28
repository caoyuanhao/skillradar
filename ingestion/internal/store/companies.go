// Package store is the Postgres persistence layer for ingestion.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/ingestion/internal/connector"
	"skillradar/ingestion/internal/diff"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) Pool() *pgxpool.Pool { return s.pool }

type Company struct {
	ID                  int64      `json:"id"`
	Name                string     `json:"name"`
	ATS                 string     `json:"ats"`
	BoardToken          string     `json:"board_token"`
	Tier                string     `json:"tier"`
	Active              bool       `json:"active"`
	NextSyncAt          time.Time  `json:"next_sync_at"`
	LastSyncedAt        *time.Time `json:"last_synced_at"`
	LastSuccessAt       *time.Time `json:"last_success_at"`
	LastChangeAt        *time.Time `json:"last_change_at"`
	ConsecutiveFailures int        `json:"consecutive_failures"`
	LastError           *string    `json:"last_error"`
	CreatedAt           time.Time  `json:"created_at"`
	OpenJobs            int        `json:"open_jobs"`
}

const companyCols = `c.id, c.name, c.ats, c.board_token, c.tier, c.active, c.next_sync_at,
	c.last_synced_at, c.last_success_at, c.last_change_at, c.consecutive_failures,
	c.last_error, c.created_at,
	(SELECT count(*) FROM ingestion.jobs j WHERE j.company_id = c.id AND j.status = 'OPEN')`

func scanCompany(row pgx.Row) (Company, error) {
	var c Company
	err := row.Scan(&c.ID, &c.Name, &c.ATS, &c.BoardToken, &c.Tier, &c.Active, &c.NextSyncAt,
		&c.LastSyncedAt, &c.LastSuccessAt, &c.LastChangeAt, &c.ConsecutiveFailures,
		&c.LastError, &c.CreatedAt, &c.OpenJobs)
	return c, err
}

// CompanySeed is one row of the seed file.
type CompanySeed struct {
	Name       string
	ATS        string
	BoardToken string
	Tier       string
}

// UpsertCompanies inserts new companies and refreshes names of known ones.
// Tier and schedule of existing companies are never overwritten.
func (s *Store) UpsertCompanies(ctx context.Context, seeds []CompanySeed) (inserted int, err error) {
	batch := &pgx.Batch{}
	for _, sd := range seeds {
		tier := sd.Tier
		if tier == "" {
			tier = "normal"
		}
		batch.Queue(`INSERT INTO ingestion.companies (name, ats, board_token, tier)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (ats, board_token) DO UPDATE SET name = EXCLUDED.name
			RETURNING (xmax = 0)`, sd.Name, sd.ATS, sd.BoardToken, tier)
	}
	br := s.pool.SendBatch(ctx, batch)
	defer br.Close()
	for _, sd := range seeds {
		var isNew bool
		if err := br.QueryRow().Scan(&isNew); err != nil {
			return inserted, fmt.Errorf("upsert %s/%s: %w", sd.ATS, sd.BoardToken, err)
		}
		if isNew {
			inserted++
		}
	}
	return inserted, nil
}

func (s *Store) ListCompanies(ctx context.Context) ([]Company, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+companyCols+` FROM ingestion.companies c ORDER BY c.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Company, error) { return scanCompany(r) })
}

func (s *Store) GetCompany(ctx context.Context, id int64) (Company, error) {
	c, err := scanCompany(s.pool.QueryRow(ctx, `SELECT `+companyCols+` FROM ingestion.companies c WHERE c.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// DueCompanies returns active companies whose next sync time has passed,
// most overdue first.
func (s *Store) DueCompanies(ctx context.Context, now time.Time, limit int) ([]Company, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+companyCols+` FROM ingestion.companies c
		WHERE c.active AND c.next_sync_at <= $1 ORDER BY c.next_sync_at LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Company, error) { return scanCompany(r) })
}

// ScheduleNext sets when the company is synced next and (optionally) its tier.
func (s *Store) ScheduleNext(ctx context.Context, id int64, next time.Time, tier string) error {
	_, err := s.pool.Exec(ctx, `UPDATE ingestion.companies
		SET next_sync_at = $2, tier = COALESCE(NULLIF($3, ''), tier) WHERE id = $1`, id, next, tier)
	return err
}

// Deactivate stops syncing a company whose board is gone and closes its open
// jobs (with job.closed events): nothing would ever close them otherwise,
// and trends would count them as open forever. Should the board come back,
// UPDATE ... SET active = true, next_sync_at = now(): the next sync reopens
// the jobs it still lists.
func (s *Store) Deactivate(ctx context.Context, id int64, reason string) error {
	reason = deactivatedPrefix + reason
	_, err := s.closeAllOpen(ctx, id, &reason)
	return err
}

// CloseJobsOfInactive closes the open jobs of companies that are already
// inactive (deactivated before Deactivate closed their jobs). Idempotent;
// run at startup. Returns the number of jobs closed.
func (s *Store) CloseJobsOfInactive(ctx context.Context) (int, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT c.id FROM ingestion.companies c
		JOIN ingestion.jobs j ON j.company_id = c.id AND j.status = 'OPEN' WHERE NOT c.active ORDER BY c.id`)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return 0, err
	}
	total := 0
	for _, id := range ids {
		n, err := s.closeAllOpen(ctx, id, nil)
		if err != nil {
			return total, fmt.Errorf("company %d: %w", id, err)
		}
		total += n
	}
	return total, nil
}

// closeAllOpen closes every open job of the company in one transaction and,
// when reason is set, deactivates the company in the same transaction.
func (s *Store) closeAllOpen(ctx context.Context, id int64, reason *string) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	var c Company
	if err := tx.QueryRow(ctx, `SELECT id, name, ats, board_token FROM ingestion.companies WHERE id = $1 FOR UPDATE`, id).
		Scan(&c.ID, &c.Name, &c.ATS, &c.BoardToken); err != nil {
		return 0, err
	}
	existing, err := loadExisting(ctx, tx, `company_id = $1 AND status = 'OPEN'`, id)
	if err != nil {
		return 0, err
	}
	stats, err := applyPlan(ctx, tx, c, diff.Plan{Close: existing}, time.Now().UTC())
	if err != nil {
		return 0, err
	}
	if reason != nil {
		if _, err := tx.Exec(ctx, `UPDATE ingestion.companies SET active = false, last_error = $2 WHERE id = $1`,
			id, *reason); err != nil {
			return 0, err
		}
	}
	return stats.Closed, tx.Commit(ctx)
}

// NotFoundStreak is the 404s a board has answered since its last successful
// sync. Other failures (timeouts, 5xx) neither count nor end it: they say
// nothing about whether the board exists.
type NotFoundStreak struct {
	Count int
	Since time.Time // the first of them; zero when Count is 0
}

// RecordFailure stores a failed sync attempt and pushes the next attempt out.
// It returns the board's 404 streak, this attempt included.
func (s *Store) RecordFailure(ctx context.Context, id int64, trigger string, started, now time.Time, syncErr error, next time.Time) (NotFoundStreak, error) {
	var streak NotFoundStreak
	msg := syncErr.Error()
	if len(msg) > 1000 {
		msg = msg[:1000]
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return streak, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	var since *time.Time
	if err := tx.QueryRow(ctx, `UPDATE ingestion.companies SET last_synced_at = $2,
		consecutive_failures = consecutive_failures + 1, last_error = $3, next_sync_at = $4,
		not_found_count = not_found_count + CASE WHEN $5 THEN 1 ELSE 0 END,
		not_found_since = CASE WHEN $5 THEN COALESCE(not_found_since, $2) ELSE not_found_since END
		WHERE id = $1 RETURNING not_found_count, not_found_since`,
		id, now, msg, next, errors.Is(syncErr, connector.ErrNotFound)).Scan(&streak.Count, &since); err != nil {
		return NotFoundStreak{}, err
	}
	if since != nil {
		streak.Since = *since
	}
	if _, err := tx.Exec(ctx, `INSERT INTO ingestion.sync_runs
		(company_id, trigger, status, started_at, finished_at, detail) VALUES ($1, $2, 'error', $3, $4, $5)`,
		id, trigger, started, now, msg); err != nil {
		return NotFoundStreak{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return NotFoundStreak{}, err
	}
	return streak, nil
}
