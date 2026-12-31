-- P8.2: the report on a finished mock interview, at most one per interview. It is
-- written in the background; a 'running' row that is too old belongs to a process
-- that died, and counts as failed.
CREATE TABLE interview.mock_evaluations (
    session_id     BIGINT      PRIMARY KEY REFERENCES interview.mock_sessions (id) ON DELETE CASCADE,
    status         TEXT        NOT NULL CHECK (status IN ('running', 'done', 'failed')),
    rubric_version TEXT,                -- scores of different versions can't be compared
    report         JSON,                -- as the interview service wrote it
    started_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at    TIMESTAMPTZ,
    CHECK ((status = 'done') = (report IS NOT NULL)),
    CHECK ((report IS NULL) = (rubric_version IS NULL)),
    CHECK ((status = 'running') = (finished_at IS NULL))
);

-- What a model call was for.
ALTER TABLE interview.model_calls ADD COLUMN purpose TEXT NOT NULL DEFAULT 'interview'
    CHECK (purpose IN ('interview', 'scoring'));
ALTER TABLE interview.model_calls ALTER COLUMN purpose DROP DEFAULT;
