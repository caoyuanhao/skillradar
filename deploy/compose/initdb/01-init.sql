-- Runs once, on first start of an empty Postgres volume.
-- Each service owns one schema (see docs/DESIGN.md §5). Tables are created
-- later by each service's own migrations (Flyway / Alembic / goose).

CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE SCHEMA IF NOT EXISTS ingestion;
CREATE SCHEMA IF NOT EXISTS skills;
CREATE SCHEMA IF NOT EXISTS core;
CREATE SCHEMA IF NOT EXISTS practice;
CREATE SCHEMA IF NOT EXISTS interview;
