-- +goose Up
-- Trend aggregates (written by analytics/trends, read by the API).
--
-- Unit of counting: a "role" = one company + one normalized title. Postings
-- repeated across locations collapse into one role; its skills are the
-- union over the postings, at the strongest requirement level.
--
-- family: a job family from skills.job_profiles, or 'tech' (all technical
-- families together). level: a seniority level, or 'all'.

-- Per ISO week (Monday). cohort 'open': roles open at any time during the
-- week (versions captured before the week ended). cohort 'new': roles first
-- seen during the week (the week tracking started is the initial crawl and
-- is not a 'new' cohort).
CREATE TABLE skills.weekly_totals (
    week      DATE NOT NULL,
    cohort    TEXT NOT NULL CHECK (cohort IN ('open', 'new')),
    family    TEXT NOT NULL,
    level     TEXT NOT NULL,
    roles     INT  NOT NULL,
    companies INT  NOT NULL,
    PRIMARY KEY (week, cohort, family, level)
);

CREATE TABLE skills.skill_weekly_stats (
    week           DATE NOT NULL,
    cohort         TEXT NOT NULL CHECK (cohort IN ('open', 'new')),
    family         TEXT NOT NULL,
    level          TEXT NOT NULL,
    skill_id       TEXT NOT NULL REFERENCES skills.skills(id) ON DELETE CASCADE,
    roles          INT  NOT NULL,  -- roles mentioning the skill at any level
    roles_required INT  NOT NULL,  -- roles requiring it
    companies      INT  NOT NULL,
    share          REAL NOT NULL,  -- roles / weekly_totals.roles
    PRIMARY KEY (week, cohort, family, level, skill_id)
);
CREATE INDEX skill_weekly_stats_skill_idx ON skills.skill_weekly_stats (skill_id, cohort, family, level, week);

-- Skill pairs over open tech roles of a week (skill_a < skill_b), with
-- enough support to be meaningful. lift = P(a,b) / (P(a) P(b)).
CREATE TABLE skills.skill_cooccurrence (
    week     DATE NOT NULL,
    skill_a  TEXT NOT NULL REFERENCES skills.skills(id) ON DELETE CASCADE,
    skill_b  TEXT NOT NULL REFERENCES skills.skills(id) ON DELETE CASCADE,
    roles    INT  NOT NULL,
    lift     REAL NOT NULL,
    pmi      REAL NOT NULL,       -- log2(lift)
    p_b_given_a REAL NOT NULL,
    p_a_given_b REAL NOT NULL,
    PRIMARY KEY (week, skill_a, skill_b),
    CHECK (skill_a < skill_b)
);
CREATE INDEX skill_cooccurrence_b_idx ON skills.skill_cooccurrence (week, skill_b);

-- A company's tech stack: share of its open tech roles mentioning a skill.
CREATE TABLE skills.company_skill_profile (
    week       DATE   NOT NULL,
    company_id BIGINT NOT NULL,
    skill_id   TEXT   NOT NULL REFERENCES skills.skills(id) ON DELETE CASCADE,
    roles      INT    NOT NULL,
    share      REAL   NOT NULL,
    PRIMARY KEY (week, company_id, skill_id)
);
CREATE INDEX company_skill_profile_skill_idx ON skills.company_skill_profile (week, skill_id);

-- Historical cross-section by the month a posting was published (source
-- date), over roles still open when tracked. Survivorship-biased: postings
-- that closed before tracking began are missing, so older months hold
-- long-lived roles. Compare shares, never counts, and label it in the UI.
CREATE TABLE skills.skill_monthly_cohorts (
    month    DATE NOT NULL,
    family   TEXT NOT NULL,
    skill_id TEXT NOT NULL REFERENCES skills.skills(id) ON DELETE CASCADE,
    roles     INT  NOT NULL,
    companies INT  NOT NULL,
    share     REAL NOT NULL,
    PRIMARY KEY (month, family, skill_id)
);
CREATE TABLE skills.monthly_cohort_totals (
    month  DATE NOT NULL,
    family TEXT NOT NULL,
    roles  INT  NOT NULL,
    PRIMARY KEY (month, family)
);

CREATE TABLE skills.trend_runs (
    id          BIGSERIAL PRIMARY KEY,
    weeks       DATE[]      NOT NULL,
    taxonomy    TEXT        NOT NULL,
    roles       INT         NOT NULL,
    duration_ms INT         NOT NULL,
    built_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE skills.trend_runs;
DROP TABLE skills.monthly_cohort_totals;
DROP TABLE skills.skill_monthly_cohorts;
DROP TABLE skills.company_skill_profile;
DROP TABLE skills.skill_cooccurrence;
DROP TABLE skills.skill_weekly_stats;
DROP TABLE skills.weekly_totals;
