-- Test only: in production these tables are created and filled by ingestion.
CREATE SCHEMA IF NOT EXISTS ingestion;
CREATE TABLE IF NOT EXISTS ingestion.companies (
    id   BIGINT PRIMARY KEY,
    name TEXT NOT NULL,
    ats  TEXT NOT NULL DEFAULT 'greenhouse'
);
CREATE TABLE IF NOT EXISTS ingestion.jobs (
    id              BIGINT PRIMARY KEY,
    company_id      BIGINT NOT NULL REFERENCES ingestion.companies (id),
    title           TEXT NOT NULL,
    location        TEXT NOT NULL DEFAULT '',
    url             TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'OPEN',
    current_version INT  NOT NULL DEFAULT 1,
    first_seen_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at       TIMESTAMPTZ
);
CREATE TABLE IF NOT EXISTS ingestion.job_versions (
    id               BIGINT PRIMARY KEY,
    job_id           BIGINT NOT NULL REFERENCES ingestion.jobs (id),
    version_no       INT NOT NULL,
    title            TEXT NOT NULL,
    description_text TEXT NOT NULL,
    captured_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- 3 (Initrode) is reserved for tests that add their own postings
INSERT INTO ingestion.companies (id, name) VALUES (1, 'Acme Robotics'), (2, 'Globex'), (3, 'Initrode') ON CONFLICT DO NOTHING;
INSERT INTO ingestion.jobs (id, company_id, title, location, url, status, current_version) VALUES
    (10, 1, 'Software Engineer, New Grad', 'Boston, MA', 'https://jobs.example/acme/10', 'OPEN', 1),
    (11, 1, 'Robotics Intern', 'Remote', 'https://jobs.example/acme/11', 'OPEN', 1),
    (20, 2, 'Data Engineer', 'New York, NY', 'https://jobs.example/globex/20', 'CLOSED', 1)
ON CONFLICT DO NOTHING;
INSERT INTO ingestion.job_versions (id, job_id, version_no, title, description_text) VALUES
    (100, 10, 1, 'Software Engineer, New Grad', 'Version 1: Python, Go, Kubernetes.'),
    (110, 11, 1, 'Robotics Intern', 'ROS and C++.'),
    (200, 20, 1, 'Data Engineer', 'SQL and Spark.')
ON CONFLICT DO NOTHING;
