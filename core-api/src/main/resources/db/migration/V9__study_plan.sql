-- P7.3: study planning. The plan itself is computed on every read (from OA
-- deadlines, mastery and the review queue), so only the user's budget is stored.
CREATE TABLE practice.study_settings (
    user_id       BIGINT      PRIMARY KEY REFERENCES core.users (id) ON DELETE CASCADE,
    daily_minutes INT         NOT NULL DEFAULT 60 CHECK (daily_minutes BETWEEN 15 AND 600),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- External (link-only) problems can't be judged here; the user marks them done
-- instead. Self-reported: sets solved_at in problem_progress, never a rating.
ALTER TABLE practice.problem_progress ADD COLUMN self_reported BOOLEAN NOT NULL DEFAULT false;
