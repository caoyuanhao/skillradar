-- Watched companies / jobs, and the user's application board.
-- target_id / job_id refer to ingestion.companies / ingestion.jobs (owned by
-- ingestion; no cross-schema foreign keys, checked by the application).

CREATE TABLE watchlist (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    target_type TEXT        NOT NULL CHECK (target_type IN ('company', 'job')),
    target_id   BIGINT      NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, target_type, target_id)
);
-- "who watches this job / company" for change notifications (P4.5)
CREATE INDEX watchlist_target_idx ON watchlist (target_type, target_id);

CREATE TABLE applications (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id        BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    job_id         BIGINT,                 -- a tracked posting, or NULL for a manual entry
    company        TEXT        NOT NULL,
    title          TEXT        NOT NULL,
    url            TEXT,
    status         TEXT        NOT NULL DEFAULT 'wishlist'
                   CHECK (status IN ('wishlist', 'applied', 'oa', 'interview', 'offer', 'rejected', 'withdrawn')),
    notes          TEXT        NOT NULL DEFAULT '',
    applied_at     TIMESTAMPTZ,
    oa_deadline    TIMESTAMPTZ,
    interview_at   TIMESTAMPTZ,
    -- JD as it was when the user applied (tracked postings only)
    jd_version_id  BIGINT,
    jd_snapshot    TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX applications_user_idx ON applications (user_id, updated_at DESC);
CREATE UNIQUE INDEX applications_user_job_key ON applications (user_id, job_id) WHERE job_id IS NOT NULL;

CREATE TABLE application_events (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    application_id BIGINT      NOT NULL REFERENCES applications (id) ON DELETE CASCADE,
    from_status    TEXT,
    to_status      TEXT        NOT NULL,
    at             TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX application_events_app_idx ON application_events (application_id, at);
