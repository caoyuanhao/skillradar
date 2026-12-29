-- P8.1: mock interviews (schema "interview"). core-api owns the schema: it keeps
-- the sessions, the transcripts and the spending. What the interviewer says is
-- decided by the interview service, which keeps nothing; plan, state and
-- messages are its data, stored as JSON (not JSONB) so they go back exactly as
-- they came: the model's API rejects a conversation whose earlier parts changed.
CREATE SCHEMA IF NOT EXISTS interview;

-- Consent to sending interviews to the model's provider. version: of the text shown.
CREATE TABLE interview.consents (
    user_id     BIGINT      PRIMARY KEY REFERENCES core.users (id) ON DELETE CASCADE,
    version     INT         NOT NULL,
    accepted_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE interview.mock_sessions (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     BIGINT      NOT NULL REFERENCES core.users (id) ON DELETE CASCADE,
    kind        TEXT        NOT NULL CHECK (kind IN ('behavioral')),
    minutes     INT         NOT NULL CHECK (minutes BETWEEN 5 AND 120),
    questions   TEXT[]      NOT NULL,            -- ids in order; the next interviews avoid them
    plan        JSON        NOT NULL,            -- prompt and questions, fixed at the start
    state       JSON        NOT NULL,            -- only phase and question are read here
    turns       INT         NOT NULL DEFAULT 0,  -- answers so far
    started_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    ends_at     TIMESTAMPTZ NOT NULL,            -- planned; the last answer may come a little later
    finished_at TIMESTAMPTZ,
    busy_until  TIMESTAMPTZ,                     -- an answer is with the interviewer
    CHECK (ends_at > started_at)
);
CREATE INDEX mock_sessions_user_idx ON interview.mock_sessions (user_id, started_at DESC);
-- At most one interview in progress per user.
CREATE UNIQUE INDEX mock_sessions_one_active ON interview.mock_sessions (user_id) WHERE finished_at IS NULL;

-- One row per exchange: an answer and what the interviewer said to it, written
-- together. Row 0 is the opening, which has no answer.
CREATE TABLE interview.mock_turns (
    session_id  BIGINT      NOT NULL REFERENCES interview.mock_sessions (id) ON DELETE CASCADE,
    seq         INT         NOT NULL,
    answer      TEXT,
    answered_at TIMESTAMPTZ,
    action      TEXT        NOT NULL,
    reason      TEXT        NOT NULL,  -- the interviewer's note; not shown during the interview
    say         TEXT        NOT NULL,
    scripted    BOOLEAN     NOT NULL,  -- said without the model
    messages    JSON        NOT NULL,  -- what this exchange adds to the model conversation
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (session_id, seq),
    CHECK ((seq = 0) = (answer IS NULL)),
    CHECK ((answer IS NULL) = (answered_at IS NULL))
);

-- Every model call, for the spending limits: numbers only. A row outlives its
-- interview and its user (losing the reference), or deleting an interview
-- would give its cost back.
CREATE TABLE interview.model_calls (
    id                 BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at                 TIMESTAMPTZ   NOT NULL DEFAULT now(),
    user_id            BIGINT        REFERENCES core.users (id) ON DELETE SET NULL,
    session_id         BIGINT        REFERENCES interview.mock_sessions (id) ON DELETE SET NULL,
    model              TEXT          NOT NULL,
    outcome            TEXT          NOT NULL,  -- ok, or why the answer could not be used
    input_tokens       INT           NOT NULL,
    cache_read_tokens  INT           NOT NULL,
    cache_write_tokens INT           NOT NULL,
    output_tokens      INT           NOT NULL,
    cost_usd           NUMERIC(10,6) NOT NULL,
    latency_ms         INT           NOT NULL
);
CREATE INDEX model_calls_at_idx ON interview.model_calls (at);
CREATE INDEX model_calls_user_idx ON interview.model_calls (user_id);
CREATE INDEX model_calls_session_idx ON interview.model_calls (session_id);
