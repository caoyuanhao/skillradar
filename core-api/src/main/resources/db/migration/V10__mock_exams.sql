-- P7.4: timed mock exams. A few unsolved problems, picked for the user's weak
-- topics and ordered easy to hard; submissions to them during the exam are
-- tagged with it. Ends when the user finishes or the time runs out (marked
-- lazily on the next read). The report is computed from the submissions.
CREATE TABLE practice.mock_exams (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     BIGINT      NOT NULL REFERENCES core.users (id) ON DELETE CASCADE,
    minutes     INT         NOT NULL CHECK (minutes BETWEEN 15 AND 240),
    focus       TEXT[]      NOT NULL DEFAULT '{}',   -- requested topics; empty: weakest topics
    started_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    ends_at     TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ,
    CHECK (ends_at > started_at)
);
CREATE INDEX mock_exams_user_idx ON practice.mock_exams (user_id, started_at DESC);
-- At most one exam in progress per user.
CREATE UNIQUE INDEX mock_exams_one_active ON practice.mock_exams (user_id) WHERE finished_at IS NULL;

CREATE TABLE practice.mock_exam_problems (
    exam_id    BIGINT NOT NULL REFERENCES practice.mock_exams (id) ON DELETE CASCADE,
    position   INT    NOT NULL,
    problem_id BIGINT NOT NULL REFERENCES practice.problems (id) ON DELETE CASCADE,
    PRIMARY KEY (exam_id, position),
    UNIQUE (exam_id, problem_id)
);

ALTER TABLE practice.submissions
    ADD COLUMN mock_exam_id BIGINT REFERENCES practice.mock_exams (id) ON DELETE SET NULL;
CREATE INDEX submissions_mock_exam_idx ON practice.submissions (mock_exam_id) WHERE mock_exam_id IS NOT NULL;
