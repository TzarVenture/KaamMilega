-- Instant Milega: after a cash kaam ends, the worker confirms the cash was received or reports it
-- was not paid (a dispute support follows up).
ALTER TABLE app.instant_jobs
    ADD COLUMN cash_status      text CHECK (cash_status IN ('received', 'not_paid')),
    ADD COLUMN cash_reported_at timestamptz;

-- Support's list of unpaid cash kaam
CREATE INDEX instant_jobs_cash_not_paid_idx ON app.instant_jobs (cash_reported_at) WHERE cash_status = 'not_paid';
