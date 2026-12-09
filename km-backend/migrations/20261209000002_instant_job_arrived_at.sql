-- Instant Milega G11: when the worker tapped "I've arrived" at the hirer's address
ALTER TABLE app.instant_jobs ADD COLUMN arrived_at timestamptz;
