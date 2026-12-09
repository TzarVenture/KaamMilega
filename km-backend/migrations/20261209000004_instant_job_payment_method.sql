-- Instant Milega G7: the hirer pays the worker in cash at the end instead of from the wallet
ALTER TABLE app.instant_jobs ADD COLUMN payment_method text NOT NULL DEFAULT 'wallet'
    CHECK (payment_method IN ('wallet', 'cash'));
