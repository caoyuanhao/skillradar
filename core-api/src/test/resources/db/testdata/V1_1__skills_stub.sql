-- Test only: in production skills.skills is created and filled by ingestion.
CREATE SCHEMA IF NOT EXISTS skills;
CREATE TABLE IF NOT EXISTS skills.categories (id TEXT PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS skills.skills (
    id        TEXT PRIMARY KEY,
    name      TEXT NOT NULL,
    category  TEXT NOT NULL REFERENCES skills.categories (id),
    parent_id TEXT
);
INSERT INTO skills.categories VALUES ('language', 'Programming languages'), ('container', 'Containers & orchestration')
ON CONFLICT DO NOTHING;
INSERT INTO skills.skills VALUES
    ('python', 'Python', 'language', NULL),
    ('go', 'Go', 'language', NULL),
    ('rust', 'Rust', 'language', NULL),
    ('kubernetes', 'Kubernetes', 'container', NULL)
ON CONFLICT DO NOTHING;
