-- Instant Milega pushes: the hirer's one "worker is almost there" alert per booking. Set when it is
-- sent, so a server restart or a second server never sends it twice.
ALTER TABLE app.instant_jobs ADD COLUMN arriving_alerted_at timestamptz;
