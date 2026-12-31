-- Problems solved by writing a function or a class, company labels, and
-- problems loaded from a folder of one's own.

-- A row here makes a problem a unit-tested one: the editor opens with
-- starter, the submission is saved as a module named solution, and the hidden
-- file tests judges it (UnitTests in judge/internal/sandbox). Each of the
-- problem's test_cases then names one test of that file in input and leaves
-- expected empty. For samples the user sees that name and what went wrong.
CREATE TABLE practice.unit_tests (
    problem_id BIGINT PRIMARY KEY REFERENCES practice.problems (id) ON DELETE CASCADE,
    language   TEXT NOT NULL CHECK (language IN ('python')),
    starter    TEXT NOT NULL CHECK (octet_length(starter) <= 65536),
    tests      TEXT NOT NULL CHECK (octet_length(tests) BETWEEN 1 AND 262144)
);

-- Companies whose OAs a problem was reported in. Matched like everywhere
-- else, by practice.company_key(name).
CREATE TABLE practice.problem_companies (
    problem_id  BIGINT NOT NULL REFERENCES practice.problems (id) ON DELETE CASCADE,
    company     TEXT   NOT NULL CHECK (length(company) BETWEEN 1 AND 200),
    company_key TEXT   NOT NULL GENERATED ALWAYS AS (practice.company_key(company)) STORED,
    PRIMARY KEY (problem_id, company_key)
);
CREATE INDEX problem_companies_key_idx ON practice.problem_companies (company_key);

-- imported: from a folder outside this repository (analytics.problems.folder).
ALTER TABLE practice.problems
    DROP CONSTRAINT problems_origin_check,
    ADD CONSTRAINT problems_origin_check CHECK (origin IN ('manual', 'generated', 'external', 'imported'));
