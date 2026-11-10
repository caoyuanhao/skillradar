-- +goose Up
CREATE SCHEMA IF NOT EXISTS ingestion;

CREATE TABLE ingestion.companies (
    id                   BIGSERIAL PRIMARY KEY,
    name                 TEXT        NOT NULL,
    ats                  TEXT        NOT NULL CHECK (ats IN ('greenhouse', 'lever', 'ashby')),
    board_token          TEXT        NOT NULL,
    tier                 TEXT        NOT NULL DEFAULT 'normal' CHECK (tier IN ('hot', 'normal', 'cold')),
    active               BOOLEAN     NOT NULL DEFAULT TRUE,
    next_sync_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_synced_at       TIMESTAMPTZ,
    last_success_at      TIMESTAMPTZ,
    last_change_at       TIMESTAMPTZ,
    consecutive_failures INT         NOT NULL DEFAULT 0,
    last_error           TEXT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (ats, board_token)
);
CREATE INDEX companies_due_idx ON ingestion.companies (next_sync_at) WHERE active;

CREATE TABLE ingestion.jobs (
    id                  BIGSERIAL PRIMARY KEY,
    company_id          BIGINT      NOT NULL REFERENCES ingestion.companies (id),
    external_id         TEXT        NOT NULL,
    title               TEXT        NOT NULL,
    location            TEXT        NOT NULL DEFAULT '',
    department          TEXT        NOT NULL DEFAULT '',
    url                 TEXT        NOT NULL DEFAULT '',
    status              TEXT        NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'CLOSED')),
    content_hash        TEXT        NOT NULL,
    current_version     INT         NOT NULL DEFAULT 1,
    miss_count          INT         NOT NULL DEFAULT 0,
    source_published_at TIMESTAMPTZ,
    source_updated_at   TIMESTAMPTZ,
    first_seen_at       TIMESTAMPTZ NOT NULL,
    last_seen_at        TIMESTAMPTZ NOT NULL,
    last_checked_at     TIMESTAMPTZ NOT NULL,
    closed_at           TIMESTAMPTZ,
    -- External IDs are namespaced by board, so uniqueness is per company.
    UNIQUE (company_id, external_id)
);
CREATE INDEX jobs_company_status_idx ON ingestion.jobs (company_id, status);
CREATE INDEX jobs_status_last_seen_idx ON ingestion.jobs (status, last_seen_at DESC);

CREATE TABLE ingestion.job_versions (
    id               BIGSERIAL PRIMARY KEY,
    job_id           BIGINT      NOT NULL REFERENCES ingestion.jobs (id),
    version_no       INT         NOT NULL,
    content_hash     TEXT        NOT NULL,
    title            TEXT        NOT NULL,
    location         TEXT        NOT NULL,
    description_text TEXT        NOT NULL,
    description_html TEXT        NOT NULL,
    captured_at      TIMESTAMPTZ NOT NULL,
    UNIQUE (job_id, version_no)
);

-- Transactional outbox: rows are written in the same transaction as the job
-- changes and relayed to Kafka afterwards (at-least-once; consumers dedupe
-- on event_id).
CREATE TABLE ingestion.outbox (
    id             BIGSERIAL PRIMARY KEY,
    event_id       UUID        NOT NULL UNIQUE,
    aggregate_type TEXT        NOT NULL,
    aggregate_id   BIGINT      NOT NULL,
    event_type     TEXT        NOT NULL,
    payload        JSONB       NOT NULL,
    occurred_at    TIMESTAMPTZ NOT NULL,
    published_at   TIMESTAMPTZ,
    attempts       INT         NOT NULL DEFAULT 0,
    last_error     TEXT
);
CREATE INDEX outbox_unpublished_idx ON ingestion.outbox (id) WHERE published_at IS NULL;

CREATE TABLE ingestion.sync_runs (
    id          BIGSERIAL PRIMARY KEY,
    company_id  BIGINT      NOT NULL REFERENCES ingestion.companies (id),
    trigger     TEXT        NOT NULL,
    status      TEXT        NOT NULL CHECK (status IN ('ok', 'anomaly', 'error')),
    started_at  TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ NOT NULL,
    fetched     INT         NOT NULL DEFAULT 0,
    created     INT         NOT NULL DEFAULT 0,
    updated     INT         NOT NULL DEFAULT 0,
    reopened    INT         NOT NULL DEFAULT 0,
    missed      INT         NOT NULL DEFAULT 0,
    closed      INT         NOT NULL DEFAULT 0,
    detail      TEXT
);
CREATE INDEX sync_runs_company_idx ON ingestion.sync_runs (company_id, started_at DESC);

-- +goose Down
DROP TABLE ingestion.sync_runs;
DROP TABLE ingestion.outbox;
DROP TABLE ingestion.job_versions;
DROP TABLE ingestion.jobs;
DROP TABLE ingestion.companies;
