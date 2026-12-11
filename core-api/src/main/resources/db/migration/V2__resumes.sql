-- Résumés and the user's skill profile.

-- The PDF lives in object storage; the extracted text stays here so skills
-- can be re-detected after a taxonomy change without re-uploading.
CREATE TABLE resumes (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id          BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    object_key       TEXT        NOT NULL,
    filename         TEXT        NOT NULL,
    size_bytes       INT         NOT NULL,
    sha256           BYTEA       NOT NULL,
    text             TEXT        NOT NULL,
    taxonomy_version TEXT,
    detected         JSONB       NOT NULL DEFAULT '[]',  -- [{id, name, category, mentions, terms}]
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX resumes_user_idx ON resumes (user_id, created_at DESC);

-- One row per (user, skill). The user's own decisions win: a skill the user
-- removed stays 'dismissed' and a manual one stays 'manual' when a new
-- résumé is detected. skill_id refers to skills.skills (owned by ingestion;
-- no cross-schema foreign key, checked by the application).
CREATE TABLE user_skills (
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    skill_id   TEXT        NOT NULL,
    state      TEXT        NOT NULL CHECK (state IN ('confirmed', 'dismissed')),
    source     TEXT        NOT NULL CHECK (source IN ('resume', 'manual')),
    resume_id  BIGINT      REFERENCES resumes (id) ON DELETE SET NULL,
    evidence   TEXT[]      NOT NULL DEFAULT '{}',  -- terms that matched in the résumé
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, skill_id)
);
