-- Test only: skill extraction results (written by ingestion's skill-extractor in production).
CREATE TABLE IF NOT EXISTS skills.job_skills (
    job_version_id BIGINT NOT NULL,
    skill_id       TEXT   NOT NULL,
    requirement    TEXT   NOT NULL,
    PRIMARY KEY (job_version_id, skill_id)
);
