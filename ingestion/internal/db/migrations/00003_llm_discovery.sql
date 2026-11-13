-- +goose Up
-- LLM-assisted skill discovery (written by analytics/skill_discovery).
-- The skills schema is migrated by ingestion; analytics only reads/writes rows.

-- Cache of LLM extractions: one paid call per (version, prompt, model).
CREATE TABLE skills.llm_extractions (
    job_version_id BIGINT      NOT NULL,
    prompt_version TEXT        NOT NULL,
    model          TEXT        NOT NULL,
    result         JSONB       NOT NULL, -- {"skills": [{"name": ..., "requirement": ...}]}
    input_tokens   INT         NOT NULL,
    output_tokens  INT         NOT NULL,
    batch_id       TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (job_version_id, prompt_version, model)
);

-- Terms the LLM reported that the taxonomy does not cover; reviewed by a
-- human before anything is added to data/skills/taxonomy.yaml.
CREATE TABLE skills.skill_candidates (
    term          TEXT PRIMARY KEY,          -- normalized
    display       TEXT        NOT NULL,      -- most common spelling
    postings      INT         NOT NULL,
    required      INT         NOT NULL,
    preferred     INT         NOT NULL,
    examples      BIGINT[]    NOT NULL,      -- job_version_ids
    status        TEXT        NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending', 'accepted', 'rejected')),
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE skills.skill_candidates;
DROP TABLE skills.llm_extractions;
