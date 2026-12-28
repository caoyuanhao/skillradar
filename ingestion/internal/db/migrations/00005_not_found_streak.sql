-- +goose Up
-- The 404s a board has answered since its last successful sync. A board is
-- given up on after a week of them; consecutive_failures cannot tell, since it
-- counts every kind of failure and five of those fit into 75 minutes.
ALTER TABLE ingestion.companies
    ADD COLUMN not_found_count INT NOT NULL DEFAULT 0,
    ADD COLUMN not_found_since TIMESTAMPTZ;

-- +goose Down
ALTER TABLE ingestion.companies
    DROP COLUMN not_found_since,
    DROP COLUMN not_found_count;
