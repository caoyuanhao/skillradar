package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"skillradar/ingestion/internal/alerts"
)

// deactivatedPrefix starts last_error of a company that Deactivate gave up
// on, telling it apart from one switched off by hand.
const deactivatedPrefix = "deactivated: "

// PipelineState reads what the alert rules look at. Whether the network is
// down is not in the database; the caller adds it.
func (s *Store) PipelineState(ctx context.Context, now time.Time) (alerts.State, error) {
	var st alerts.State
	var lastSuccess, lastBuild *time.Time
	var slots int
	// The collector counts as at work in every 10-minute slot with a sync.
	if err := s.pool.QueryRow(ctx, `SELECT
		(SELECT max(last_success_at) FROM ingestion.companies),
		(SELECT count(*) FROM ingestion.companies WHERE active AND next_sync_at < $1),
		(SELECT count(*) FROM ingestion.job_versions v WHERE v.captured_at < $2
			AND NOT EXISTS (SELECT 1 FROM skills.job_profiles p WHERE p.job_version_id = v.id)),
		(SELECT max(built_at) FROM skills.trend_runs),
		(SELECT count(DISTINCT date_bin('10 minutes', finished_at, 'epoch')) FROM ingestion.sync_runs
			WHERE finished_at > coalesce((SELECT max(built_at) FROM skills.trend_runs), '-infinity'))`,
		now.Add(-alerts.OverdueAfter), now.Add(-alerts.ExtractWithin)).
		Scan(&lastSuccess, &st.Overdue, &st.Unextracted, &lastBuild, &slots); err != nil {
		return st, fmt.Errorf("pipeline state: %w", err)
	}
	if lastSuccess != nil {
		st.LastSuccess = *lastSuccess
	}
	if lastBuild != nil {
		st.LastBuild = *lastBuild
	}
	st.WorkedSinceBuild = time.Duration(slots) * 10 * time.Minute

	rows, err := s.pool.Query(ctx, `SELECT ats, count(*), count(*) FILTER (WHERE consecutive_failures >= $1),
			coalesce((array_agg(last_error ORDER BY last_synced_at DESC) FILTER (WHERE consecutive_failures >= $1))[1], '')
		FROM ingestion.companies WHERE active GROUP BY ats ORDER BY ats`, alerts.FailingAfter)
	if err != nil {
		return st, fmt.Errorf("platforms: %w", err)
	}
	if st.Platforms, err = pgx.CollectRows(rows, pgx.RowToStructByPos[alerts.Platform]); err != nil {
		return st, fmt.Errorf("platforms: %w", err)
	}

	// Full days only: each day is told once, so its list must be complete.
	// Nothing syncs a company after it was deactivated, so last_synced_at is
	// when that happened.
	today := now.UTC().Truncate(24 * time.Hour)
	rows, err = s.pool.Query(ctx, `SELECT date_trunc('day', last_synced_at, 'UTC'), array_agg(name ORDER BY name)
		FROM ingestion.companies
		WHERE NOT active AND starts_with(last_error, $1) AND last_synced_at >= $2 AND last_synced_at < $3
		GROUP BY 1 ORDER BY 1`, deactivatedPrefix, today.AddDate(0, 0, -alerts.DeactivatedDays), today)
	if err != nil {
		return st, fmt.Errorf("deactivated companies: %w", err)
	}
	if st.Deactivated, err = pgx.CollectRows(rows, pgx.RowToStructByPos[alerts.DeactivatedDay]); err != nil {
		return st, fmt.Errorf("deactivated companies: %w", err)
	}
	for i := range st.Deactivated {
		st.Deactivated[i].Day = st.Deactivated[i].Day.UTC()
	}
	return st, nil
}
