-- In-app notifications from posting changes (jobs.changed events).
CREATE TABLE notifications (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    event_id   TEXT        NOT NULL,   -- source event; at-least-once delivery is deduplicated here
    type       TEXT        NOT NULL CHECK (type IN ('job_created', 'job_updated', 'job_closed', 'job_reopened')),
    reason     TEXT        NOT NULL CHECK (reason IN ('watched_job', 'applied_job', 'watched_company')),
    job_id     BIGINT      NOT NULL,
    company_id BIGINT      NOT NULL,
    company    TEXT        NOT NULL,
    title      TEXT        NOT NULL,
    version    INT         NOT NULL,   -- JD version after the change
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    read_at    TIMESTAMPTZ,
    UNIQUE (user_id, event_id)
);
CREATE INDEX notifications_user_idx ON notifications (user_id, created_at DESC);
CREATE INDEX notifications_unread_idx ON notifications (user_id) WHERE read_at IS NULL;

-- applications are looked up by job for change notifications
CREATE INDEX applications_job_idx ON applications (job_id) WHERE job_id IS NOT NULL;
