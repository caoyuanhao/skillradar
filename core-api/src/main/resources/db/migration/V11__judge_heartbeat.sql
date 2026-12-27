-- The judge refreshes heartbeat_at while it runs a submission. A running
-- submission whose heartbeat stopped lost its worker (crash, restart, Docker
-- Desktop going down) and is re-queued within about a minute, instead of
-- after the 10-minute upper bound on one judging run.
ALTER TABLE practice.submissions ADD COLUMN heartbeat_at TIMESTAMPTZ;
