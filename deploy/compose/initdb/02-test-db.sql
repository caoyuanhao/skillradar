-- Separate database for integration tests (tests TRUNCATE tables).
CREATE DATABASE skillradar_test;
\connect skillradar_test
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
