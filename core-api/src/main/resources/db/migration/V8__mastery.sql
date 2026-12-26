-- P7.1: mastery per topic (Elo) and spaced review of solved problems (SM-2).
-- Written by core-api when a judged submission comes back
-- (practice.MasteryService); every submission is rated at most once.

-- A problem's rating is a base for its difficulty (easy 1100, medium 1400,
-- hard 1700, see MasteryMath) plus this offset, learned from first attempts.
ALTER TABLE practice.problems ADD COLUMN rating_offset REAL NOT NULL DEFAULT 0;

CREATE TABLE practice.mastery (
    user_id    BIGINT      NOT NULL REFERENCES core.users (id) ON DELETE CASCADE,
    tag        TEXT        NOT NULL REFERENCES practice.tags (slug) ON DELETE CASCADE,
    rating     REAL        NOT NULL DEFAULT 1200,
    attempts   INT         NOT NULL DEFAULT 0,  -- rated submissions on problems with this tag
    solved     INT         NOT NULL DEFAULT 0,  -- distinct problems solved
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, tag)
);

-- One row per user and problem tried: how many rated attempts it took, and
-- once solved, the SM-2 review schedule.
CREATE TABLE practice.problem_progress (
    user_id       BIGINT      NOT NULL REFERENCES core.users (id) ON DELETE CASCADE,
    problem_id    BIGINT      NOT NULL REFERENCES practice.problems (id) ON DELETE CASCADE,
    attempts      INT         NOT NULL DEFAULT 0,   -- rated attempts up to and including the first AC
    solved_at     TIMESTAMPTZ,
    easiness      REAL        NOT NULL DEFAULT 2.5, -- SM-2 easiness factor
    repetitions   INT         NOT NULL DEFAULT 0,   -- successful reviews in a row
    interval_days INT         NOT NULL DEFAULT 0,
    due_on        DATE,                             -- next review; null until solved
    reviews       INT         NOT NULL DEFAULT 0,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, problem_id)
);

CREATE INDEX problem_progress_due_idx ON practice.problem_progress (user_id, due_on) WHERE due_on IS NOT NULL;

-- Ledger: a submission is rated once, whether the Kafka push or the
-- catch-up sweep gets to it first. kind says what it counted as.
CREATE TABLE practice.rated_submissions (
    submission_id BIGINT      PRIMARY KEY REFERENCES practice.submissions (id) ON DELETE CASCADE,
    kind          TEXT        NOT NULL CHECK (kind IN ('attempt', 'review', 'ignored')),
    rated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
