package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/judge/internal/checker"
	"skillradar/judge/internal/sandbox"
)

// MaxAttempts is how often a submission is tried before it is given up as a
// system error (judge crashes, Docker failures).
const MaxAttempts = 3

// Store is the judge's view of practice.submissions (owned and migrated by
// core-api, core-api/src/main/resources/db/migration/V6__practice.sql).
//
// The database, not Kafka, is the source of truth: a submission is claimed
// with a conditional UPDATE, so duplicate or replayed messages are no-ops,
// and the sweeper re-announces work whose message was lost.
type Store struct {
	DB *pgxpool.Pool
}

// Job is a claimed submission with everything needed to judge it.
type Job struct {
	SubmissionID int64
	UserID       int64
	ProblemID    int64
	Attempt      int
	Request      sandbox.Request
	Samples      map[int]bool   // test ID (1-based) -> is a sample
	Names        map[int]string // names of the sample unit tests, by test ID
}

// Claim moves a queued submission to running and loads its problem and
// tests. It returns nil (no error) if the submission is not queued: already
// taken by another worker, finished, or unknown.
func (s *Store) Claim(ctx context.Context, id int64) (*Job, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	j := &Job{SubmissionID: id, Samples: map[int]bool{}, Names: map[int]string{}}
	var checkerJSON []byte
	err = tx.QueryRow(ctx, `
		UPDATE practice.submissions s
		SET status = 'running', attempts = attempts + 1, started_at = now(), heartbeat_at = now()
		FROM practice.problems p
		WHERE s.id = $1 AND s.status = 'queued' AND p.id = s.problem_id
		RETURNING s.user_id, s.problem_id, s.attempts, s.language, s.source,
		          p.time_limit_ms, p.memory_limit_mb, p.checker,
		          coalesce((SELECT u.tests FROM practice.unit_tests u WHERE u.problem_id = p.id), '')`, id).
		Scan(&j.UserID, &j.ProblemID, &j.Attempt, &j.Request.Language, &j.Request.Source,
			&j.Request.TimeLimitMillis, &j.Request.MemoryLimitMB, &checkerJSON, &j.Request.UnitTests)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim %d: %w", id, err)
	}
	// The unit tests of a problem in several levels are its scale: users need
	// to see which levels work, not only the first test that fails.
	j.Request.RunAll = j.Request.UnitTests != ""
	var chk checker.Spec
	if len(checkerJSON) > 0 {
		if err := json.Unmarshal(checkerJSON, &chk); err != nil {
			return nil, fmt.Errorf("problem %d checker: %w", j.ProblemID, err)
		}
	}
	j.Request.Checker = chk

	rows, err := tx.Query(ctx, `
		SELECT input, expected, is_sample FROM practice.test_cases
		WHERE problem_id = $1 ORDER BY ordinal`, j.ProblemID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var tc sandbox.TestCase
		var sample bool
		if err := rows.Scan(&tc.Input, &tc.Expected, &sample); err != nil {
			return nil, err
		}
		j.Request.Tests = append(j.Request.Tests, tc)
		j.Samples[len(j.Request.Tests)] = sample
		if sample && j.Request.UnitTests != "" {
			j.Names[len(j.Request.Tests)] = tc.Input
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return j, tx.Commit(ctx)
}

// TestSummary is what users see of one test. Hidden tests report only the
// verdict and resources: output, stderr or a unit test's name would reveal
// what they check.
type TestSummary struct {
	ID         int             `json:"id"`
	Name       string          `json:"name,omitempty"`
	Verdict    sandbox.Verdict `json:"verdict"`
	TimeMillis int64           `json:"timeMs"`
	MemoryKB   int64           `json:"memoryKb"`
	Sample     bool            `json:"sample"`
	Reason     string          `json:"reason,omitempty"`
	Output     string          `json:"output,omitempty"`
	Stderr     string          `json:"stderr,omitempty"`
}

// Summaries converts sandbox results for storage.
func (j *Job) Summaries(res sandbox.Result) []TestSummary {
	out := make([]TestSummary, 0, len(res.Tests))
	for _, t := range res.Tests {
		s := TestSummary{ID: t.ID, Verdict: t.Verdict, TimeMillis: t.TimeMillis, MemoryKB: t.MemoryKB, Sample: j.Samples[t.ID]}
		if s.Sample {
			s.Name, s.Reason, s.Output, s.Stderr = j.Names[t.ID], t.Reason, t.Output, t.Stderr
		} else if t.Verdict == sandbox.RE && t.Signal != "" {
			s.Reason = t.Reason // "killed by SIGSEGV" says nothing about the input
		}
		out = append(out, s)
	}
	return out
}

// Finish stores the verdict. It only applies to the attempt that claimed the
// submission, so a worker that was presumed dead cannot overwrite a retry.
func (s *Store) Finish(ctx context.Context, j *Job, res sandbox.Result) (bool, error) {
	results, err := json.Marshal(j.Summaries(res))
	if err != nil {
		return false, err
	}
	tag, err := s.DB.Exec(ctx, `
		UPDATE practice.submissions
		SET status = 'done', verdict = $3, passed = $4, total = $5, time_ms = $6, memory_kb = $7,
		    compile_output = NULLIF($8, ''), results = $9, message = NULLIF($10, ''), finished_at = now()
		WHERE id = $1 AND attempts = $2 AND status = 'running'`,
		j.SubmissionID, j.Attempt, string(res.Verdict), res.Passed, res.Total,
		res.TimeMillis, res.MemoryKB, res.CompileOutput, results, res.Message)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// Retry puts a submission whose attempt failed for system reasons back in the
// queue. The sweeper re-announces it after QueuedGrace, which spaces retries.
func (s *Store) Retry(ctx context.Context, j *Job, message string) (bool, error) {
	tag, err := s.DB.Exec(ctx, `
		UPDATE practice.submissions
		SET status = 'queued', enqueued_at = now(), started_at = NULL, heartbeat_at = NULL, message = $3
		WHERE id = $1 AND attempts = $2 AND status = 'running'`, j.SubmissionID, j.Attempt, message)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// Release returns a submission interrupted by shutdown without counting the
// attempt, and makes it due for re-announcement right away.
func (s *Store) Release(ctx context.Context, j *Job) error {
	_, err := s.DB.Exec(ctx, `
		UPDATE practice.submissions
		SET status = 'queued', attempts = attempts - 1, started_at = NULL, heartbeat_at = NULL, enqueued_at = now() - interval '1 day'
		WHERE id = $1 AND attempts = $2 AND status = 'running'`, j.SubmissionID, j.Attempt)
	return err
}

// Heartbeat marks the job as still being judged. It matches the attempt, so
// a worker that lost the job to the sweeper cannot keep it alive.
func (s *Store) Heartbeat(ctx context.Context, j *Job) error {
	_, err := s.DB.Exec(ctx, `
		UPDATE practice.submissions SET heartbeat_at = now()
		WHERE id = $1 AND attempts = $2 AND status = 'running'`, j.SubmissionID, j.Attempt)
	return err
}

// SweepResult lists what a sweep changed.
type SweepResult struct {
	Reannounce []int64 // queued again (stale) or never picked up: publish again
	GaveUp     []int64 // too many attempts: finished as SE
}

// Sweep recovers lost work: submissions still queued after queuedGrace
// (their message was lost or a retry is due) and submissions running longer
// without a heartbeat for runningStale (their worker died).
func (s *Store) Sweep(ctx context.Context, queuedGrace, runningStale time.Duration) (SweepResult, error) {
	var out SweepResult
	collect := func(sql string, args ...any) ([]int64, error) {
		rows, err := s.DB.Query(ctx, sql, args...)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowTo[int64])
	}
	var err error
	if out.GaveUp, err = collect(`
		UPDATE practice.submissions
		SET status = 'done', verdict = 'SE', finished_at = now(),
		    message = COALESCE(message || '; ', '') || 'judging failed ' || attempts || ' times'
		WHERE status IN ('running', 'queued') AND attempts >= $1
		  AND COALESCE(heartbeat_at, started_at, enqueued_at) < now() - make_interval(secs => $2)
		RETURNING id`, MaxAttempts, runningStale.Seconds()); err != nil {
		return out, err
	}
	if out.Reannounce, err = collect(`
		UPDATE practice.submissions
		SET status = 'queued', started_at = NULL, heartbeat_at = NULL, enqueued_at = now()
		WHERE (status = 'running' AND COALESCE(heartbeat_at, started_at) < now() - make_interval(secs => $1) AND attempts < $3)
		   OR (status = 'queued' AND enqueued_at < now() - make_interval(secs => $2) AND attempts < $3)
		RETURNING id`, runningStale.Seconds(), queuedGrace.Seconds(), MaxAttempts); err != nil {
		return out, err
	}
	return out, nil
}
