-- P5: problems, their test cases and judged submissions (schema "practice").
-- core-api owns the schema; the judge claims queued submissions and writes
-- their results (see judge/internal/worker).

CREATE SCHEMA IF NOT EXISTS practice;

CREATE TABLE practice.problems (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug            TEXT        NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    title           TEXT        NOT NULL,
    statement       TEXT        NOT NULL DEFAULT '',   -- Markdown
    difficulty      TEXT        NOT NULL CHECK (difficulty IN ('easy', 'medium', 'hard')),
    tags            TEXT[]      NOT NULL DEFAULT '{}',
    -- manual: written here with tests; generated: P6 pipeline; external: a
    -- link to another site (no statement or tests stored).
    origin          TEXT        NOT NULL CHECK (origin IN ('manual', 'generated', 'external')),
    external_url    TEXT,
    time_limit_ms   INT         NOT NULL DEFAULT 1000 CHECK (time_limit_ms BETWEEN 100 AND 10000),
    memory_limit_mb INT         NOT NULL DEFAULT 256 CHECK (memory_limit_mb BETWEEN 16 AND 1024),
    checker         JSONB       NOT NULL DEFAULT '{}', -- {"mode": "tokens"|"lines"|"exact"|"float", "epsilon": 1e-6}
    status          TEXT        NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((origin = 'external') = (external_url IS NOT NULL))
);

CREATE TABLE practice.test_cases (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    problem_id BIGINT  NOT NULL REFERENCES practice.problems (id) ON DELETE CASCADE,
    ordinal    INT     NOT NULL,
    input      TEXT    NOT NULL,
    expected   TEXT    NOT NULL,
    -- Samples are shown with the statement; their output previews are shown
    -- in results. Hidden tests only report a verdict.
    is_sample  BOOLEAN NOT NULL DEFAULT false,
    UNIQUE (problem_id, ordinal)
);

CREATE TABLE practice.submissions (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id        BIGINT      NOT NULL REFERENCES core.users (id) ON DELETE CASCADE,
    problem_id     BIGINT      NOT NULL REFERENCES practice.problems (id) ON DELETE CASCADE,
    language       TEXT        NOT NULL CHECK (language IN ('cpp', 'java', 'python')),
    source         TEXT        NOT NULL CHECK (octet_length(source) <= 65536),
    -- queued -> running -> done. A crashed attempt goes back to queued (at
    -- most 3 attempts); after that the submission is done with verdict SE.
    status         TEXT        NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'done')),
    verdict        TEXT        CHECK (verdict IN ('AC', 'WA', 'TLE', 'MLE', 'OLE', 'RE', 'CE', 'SE')),
    passed         INT,
    total          INT,
    time_ms        INT,        -- max CPU time over tests
    memory_kb      INT,        -- max peak memory over tests
    compile_output TEXT,
    results        JSONB,      -- per test: verdict, time, memory; output previews for samples only
    message        TEXT,       -- system error detail
    attempts       INT         NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    enqueued_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at     TIMESTAMPTZ,
    finished_at    TIMESTAMPTZ,
    CHECK ((status = 'done') = (verdict IS NOT NULL))
);

CREATE INDEX submissions_user_idx ON practice.submissions (user_id, created_at DESC);
CREATE INDEX submissions_user_problem_idx ON practice.submissions (user_id, problem_id, created_at DESC);
-- The judge's sweeper scans only unfinished work.
CREATE INDEX submissions_pending_idx ON practice.submissions (status, enqueued_at) WHERE status <> 'done';
