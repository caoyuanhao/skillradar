-- +goose Up
-- Skill extraction results (owned by `ingestion extract`). Rows reference
-- ingestion.job_versions by id without a foreign key so the two schemas can
-- be migrated or moved independently.
CREATE SCHEMA IF NOT EXISTS skills;

CREATE TABLE skills.categories (
    id   TEXT PRIMARY KEY,
    name TEXT NOT NULL
);

CREATE TABLE skills.skills (
    id        TEXT PRIMARY KEY,
    name      TEXT NOT NULL,
    category  TEXT NOT NULL REFERENCES skills.categories (id),
    parent_id TEXT REFERENCES skills.skills (id) DEFERRABLE INITIALLY DEFERRED
);

CREATE TABLE skills.taxonomy_versions (
    version     TEXT PRIMARY KEY,
    skill_count INT         NOT NULL,
    loaded_at   TIMESTAMPTZ NOT NULL
);

-- One row per extracted job version. taxonomy_version records which
-- taxonomy produced it; a different current version marks the row stale.
CREATE TABLE skills.job_profiles (
    job_version_id      BIGINT PRIMARY KEY,
    job_id              BIGINT      NOT NULL,
    company_id          BIGINT      NOT NULL,
    level               TEXT        NOT NULL,
    family              TEXT        NOT NULL,
    is_tech             BOOLEAN     NOT NULL,
    level_rule          TEXT        NOT NULL,
    family_rule         TEXT        NOT NULL,
    min_years           INT,
    skill_count         INT         NOT NULL,
    boilerplate_dropped INT         NOT NULL,
    taxonomy_version    TEXT        NOT NULL,
    extracted_at        TIMESTAMPTZ NOT NULL
);
CREATE INDEX job_profiles_job_idx ON skills.job_profiles (job_id);
CREATE INDEX job_profiles_family_level_idx ON skills.job_profiles (family, level);

CREATE TABLE skills.job_skills (
    job_version_id BIGINT NOT NULL,
    skill_id       TEXT   NOT NULL REFERENCES skills.skills (id) ON DELETE CASCADE,
    requirement    TEXT   NOT NULL CHECK (requirement IN ('required', 'preferred', 'mentioned')),
    mentions       INT    NOT NULL,
    first_offset   INT    NOT NULL,
    PRIMARY KEY (job_version_id, skill_id)
);
CREATE INDEX job_skills_skill_idx ON skills.job_skills (skill_id, requirement);

-- +goose Down
DROP TABLE skills.job_skills;
DROP TABLE skills.job_profiles;
DROP TABLE skills.taxonomy_versions;
DROP TABLE skills.skills;
DROP TABLE skills.categories;
