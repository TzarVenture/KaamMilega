-- Instant Milega: a kaam left running is ended by the server. reminded_at is when both sides were
-- told it is still running; auto_ended marks a kaam the server ended (billed up to reminded_at),
-- so support can check it if the hirer disputes the bill.
ALTER TABLE app.instant_jobs
    ADD COLUMN reminded_at timestamptz,
    ADD COLUMN auto_ended  boolean NOT NULL DEFAULT false;

CREATE INDEX instant_jobs_running_idx ON app.instant_jobs (started_at) WHERE status = 'IN_PROGRESS';
