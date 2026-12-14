-- Instant Milega: the bill PDF is emailed once to each side of a paid booking. Each column is set
-- when that side's email is claimed, so a second trigger never sends it again.
ALTER TABLE app.instant_jobs
    ADD COLUMN hirer_bill_emailed_at  timestamptz,
    ADD COLUMN worker_bill_emailed_at timestamptz;
