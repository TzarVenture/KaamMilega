-- Instant Milega: a worker can cancel a booking they accepted, and a worker who never arrives is a
-- no-show. Both are counted on the worker. A worker who cancelled a booking can't take it again.
ALTER TABLE app.instant_workers
    ADD COLUMN cancels  integer NOT NULL DEFAULT 0 CHECK (cancels >= 0),
    ADD COLUMN no_shows integer NOT NULL DEFAULT 0 CHECK (no_shows >= 0);

ALTER TABLE app.instant_job_offers DROP CONSTRAINT instant_job_offers_outcome_check;
ALTER TABLE app.instant_job_offers ADD CONSTRAINT instant_job_offers_outcome_check
    CHECK (outcome IN ('pending', 'accepted', 'declined', 'expired', 'withdrawn', 'worker_cancelled'));

-- The background no-show check: accepted bookings the worker hasn't arrived at
CREATE INDEX instant_jobs_not_arrived_idx ON app.instant_jobs (matched_at) WHERE status = 'ACCEPTED' AND arrived_at IS NULL;
