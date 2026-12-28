-- P7.2: company OA profiles. What an OA at a company tends to ask, estimated
-- from a public index of reported questions (counts only: no titles, no
-- statements) and from what users report about their own OAs (labels only:
-- there is no free-text field besides the company name, which is never shown
-- to other users).

-- "Stripe, Inc." and "stripe" are the same company. The one definition both
-- the loader (analytics) and core-api use. Names without a-z or 0-9 keep
-- their lower-cased text.
CREATE FUNCTION practice.company_key(name TEXT) RETURNS TEXT
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT coalesce(
        nullif(regexp_replace(
            regexp_replace(lower(btrim(name)), '[,\s]+(inc|llc|ltd|corp|corporation)\.?$', ''),
            '[^a-z0-9]', '', 'g'), ''),
        lower(btrim(name)))
$$;

-- Loaded from data/oa/index.json by analytics.oa.index; one row.
CREATE TABLE practice.oa_index (
    id             BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
    source         TEXT             NOT NULL,
    source_url     TEXT             NOT NULL,
    license        TEXT             NOT NULL,
    as_of          DATE             NOT NULL,
    prior_strength DOUBLE PRECISION NOT NULL CHECK (prior_strength > 0),
    design_share   DOUBLE PRECISION NOT NULL CHECK (design_share BETWEEN 0 AND 1),
    prior          JSONB            NOT NULL,  -- topic -> share of coding OA questions that touch it
    children       JSONB            NOT NULL   -- narrower topic -> {parent, share of the parent}
);

CREATE TABLE practice.oa_index_companies (
    company_key   TEXT PRIMARY KEY,
    name          TEXT  NOT NULL,
    questions     INT   NOT NULL,  -- OA questions of any kind
    coding        INT   NOT NULL,  -- algorithm questions
    labelled      INT   NOT NULL,  -- algorithm questions with topic labels
    design        INT   NOT NULL,  -- object-oriented design questions
    topics        JSONB NOT NULL,  -- topic -> labelled questions that touch it
    difficulty    JSONB NOT NULL,  -- easy / medium / hard -> coding questions
    formats       JSONB NOT NULL,  -- kind -> questions
    last_reported TEXT             -- YYYY-MM
);

CREATE TABLE practice.oa_reports (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     BIGINT      NOT NULL REFERENCES core.users (id) ON DELETE CASCADE,
    company     TEXT        NOT NULL CHECK (length(company) BETWEEN 1 AND 200),
    company_key TEXT        NOT NULL GENERATED ALWAYS AS (practice.company_key(company)) STORED,
    taken_on    DATE        NOT NULL CHECK (extract(day FROM taken_on) = 1),  -- the month
    platform    TEXT        NOT NULL CHECK (platform IN
                    ('codesignal', 'hackerrank', 'codility', 'hackerearth', 'coderpad', 'leetcode',
                     'company', 'other', 'unknown')),
    minutes     INT CHECK (minutes BETWEEN 10 AND 600),
    questions   JSONB       NOT NULL CHECK (jsonb_typeof(questions) = 'array'
                    AND jsonb_array_length(questions) BETWEEN 1 AND 10),  -- [{topics: [], difficulty}]
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, company_key, taken_on)
);
CREATE INDEX oa_reports_company_idx ON practice.oa_reports (company_key);

-- The company a mock exam was composed for, if any.
ALTER TABLE practice.mock_exams ADD COLUMN company TEXT;
