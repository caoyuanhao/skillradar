package store

import (
	"context"
	"reflect"
	"testing"
	"time"

	"skillradar/ingestion/internal/alerts"
)

func TestPipelineState(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := s.Pool().Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`DELETE FROM skills.trend_runs`)
	t.Cleanup(func() { exec(`DELETE FROM skills.trend_runs`) })

	// The end of 27 December in Boston, the 28th in UTC.
	now := time.Date(2026, 12, 28, 3, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	const day = 24 * time.Hour

	empty, err := s.PipelineState(ctx, now)
	if err != nil || !reflect.DeepEqual(alerts.Check(empty, now, ""), []alerts.Alert{}) || !empty.LastSuccess.IsZero() {
		t.Fatalf("empty database: %+v %v", empty, err)
	}

	company := func(name, ats string, active bool, nextSync, lastSynced time.Time, failures int, lastError any) {
		t.Helper()
		exec(`INSERT INTO ingestion.companies (name, ats, board_token, active, next_sync_at, last_synced_at,
			last_success_at, consecutive_failures, last_error)
			VALUES ($1, $2, $1, $3, $4, $5, CASE WHEN $6 = 0 THEN $5::timestamptz END, $6, $7)`,
			name, ats, active, nextSync, lastSynced, failures, lastError)
	}
	company("fine", "ashby", true, now.Add(time.Hour), ago(2*time.Hour), 0, nil)
	company("just due", "ashby", true, ago(59*time.Minute), ago(day), 0, nil)
	company("waiting", "lever", true, ago(61*time.Minute), ago(day), 0, nil)
	company("failing", "ashby", true, now.Add(time.Hour), ago(3*time.Hour), 3, "HTTP 500 older")
	company("failing again", "ashby", true, now.Add(time.Hour), ago(time.Hour), 4, "HTTP 500 newer")
	company("failed twice", "ashby", true, now.Add(time.Hour), ago(time.Minute), 2, "timeout")
	// Inactive companies are never overdue and belong to no platform.
	company("Zeta", "lever", false, ago(day), ago(4*time.Hour), 5, "deactivated: board not found") // 27 Dec 23:00 UTC
	company("Beta", "ashby", false, ago(day), ago(20*time.Hour), 5, "deactivated: board not found")
	company("Older", "ashby", false, ago(day), time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), 5, "deactivated: x")
	company("too old", "ashby", false, ago(day), time.Date(2026, 12, 20, 23, 59, 0, 0, time.UTC), 5, "deactivated: x")
	company("today", "ashby", false, ago(day), ago(time.Hour), 5, "deactivated: x") // its day is not over
	company("by hand", "ashby", false, ago(day), ago(day), 0, nil)

	// Versions: one old without skills, one old with, one still fresh.
	exec(`INSERT INTO ingestion.jobs (id, company_id, external_id, title, content_hash, first_seen_at, last_seen_at, last_checked_at)
		SELECT 1, min(id), 'j', 'SWE', 'h', $1, $1, $1 FROM ingestion.companies`, now)
	exec(`INSERT INTO ingestion.job_versions (id, job_id, version_no, content_hash, title, location, description_text, description_html, captured_at)
		VALUES (1, 1, 1, 'a', 'SWE', '', '', '', $1), (2, 1, 2, 'b', 'SWE', '', '', '', $1), (3, 1, 3, 'c', 'SWE', '', '', '', $2)`,
		ago(4*time.Hour), ago(2*time.Hour))
	exec(`INSERT INTO skills.job_profiles (job_version_id, job_id, company_id, level, family, is_tech, level_rule, family_rule,
			skill_count, boilerplate_dropped, taxonomy_version, extracted_at)
		SELECT 1, 1, company_id, 'mid', 'software', true, '', '', 0, 0, 'v', $1 FROM ingestion.jobs`, now)

	// Work since the last build: two syncs share a 10-minute slot.
	exec(`INSERT INTO skills.trend_runs (weeks, taxonomy, roles, duration_ms, built_at) VALUES ('{}', 'v', 0, 0, $1), ('{}', 'v', 0, 0, $2)`,
		ago(5*day), ago(2*day))
	for _, at := range []time.Duration{3 * day, 30 * time.Hour, 30*time.Hour - time.Minute, 5 * time.Hour} {
		exec(`INSERT INTO ingestion.sync_runs (company_id, trigger, status, started_at, finished_at)
			SELECT min(id), 'scheduled', 'ok', $1, $1 FROM ingestion.companies`, ago(at))
	}

	got, err := s.PipelineState(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	got.LastSuccess, got.LastBuild = got.LastSuccess.UTC(), got.LastBuild.UTC()
	want := alerts.State{
		LastSuccess: ago(2 * time.Hour),
		Overdue:     1,
		Platforms: []alerts.Platform{
			{ATS: "ashby", Active: 5, Failing: 2, LastError: "HTTP 500 newer"},
			{ATS: "lever", Active: 1},
		},
		Unextracted:      1,
		LastBuild:        ago(2 * day),
		WorkedSinceBuild: 20 * time.Minute,
		Deactivated: []alerts.DeactivatedDay{
			{Day: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), Names: []string{"Older"}},
			{Day: time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC), Names: []string{"Beta", "Zeta"}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("state:\n got %+v\nwant %+v", got, want)
	}
}

// What Deactivate writes is what PipelineState looks for.
func TestDeactivatedCompanyIsReportedTheNextDay(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	c := seedCompany(t, s)
	at := time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC)
	if _, err := s.RecordFailure(ctx, c.ID, "test", at, at, context.DeadlineExceeded, at); err != nil {
		t.Fatal(err)
	}
	if err := s.Deactivate(ctx, c.ID, "board not found 14 times"); err != nil {
		t.Fatal(err)
	}
	for when, want := range map[time.Time]int{at.Add(time.Hour): 0, at.Add(4 * time.Hour): 1, at.AddDate(0, 0, 7): 1, at.AddDate(0, 0, 8): 0} {
		st, err := s.PipelineState(ctx, when)
		if err != nil {
			t.Fatal(err)
		}
		if len(st.Deactivated) != want {
			t.Errorf("at %v: %+v, want %d day(s)", when, st.Deactivated, want)
		}
	}
	got, err := s.GetCompany(ctx, c.ID)
	if err != nil || got.Active || got.LastError == nil || *got.LastError != "deactivated: board not found 14 times" {
		t.Errorf("company: %+v %v", got, err)
	}
}
