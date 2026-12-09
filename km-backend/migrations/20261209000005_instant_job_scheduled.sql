-- Instant Milega G8: bookings for a later time. They wait as SCHEDULED and start the usual search
-- 30 minutes before scheduled_at.
ALTER TABLE app.instant_jobs ADD COLUMN scheduled_at timestamptz;

ALTER TABLE app.instant_jobs DROP CONSTRAINT instant_jobs_status_check;
ALTER TABLE app.instant_jobs ADD CONSTRAINT instant_jobs_status_check
    CHECK (status IN ('SCHEDULED', 'DISPATCHING', 'ACCEPTED', 'IN_PROGRESS', 'COMPLETED', 'CLOSED', 'CANCELLED', 'EXPIRED'));

CREATE INDEX instant_jobs_scheduled_idx ON app.instant_jobs (scheduled_at) WHERE status = 'SCHEDULED';
