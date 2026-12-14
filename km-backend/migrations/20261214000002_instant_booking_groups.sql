-- Instant Milega multi-worker bookings (G10): one booking for 2 to 5 workers doing the same task.
-- The booking is a group; each worker gets a normal instant_jobs row of their own (codes, pay,
-- cancel rules, rating, receipt), linked to the group by group_id. A one-worker booking has no group.

CREATE TABLE app.instant_booking_groups (
    id             app.object_id PRIMARY KEY,
    recruiter_id   app.object_id NOT NULL,
    workers_wanted integer       NOT NULL CHECK (workers_wanted BETWEEN 2 AND 5),
    -- searching until the search ends (the push to the hirer goes out once, when it flips to ended),
    -- or cancelled when the hirer calls off the whole booking
    status         text          NOT NULL DEFAULT 'searching' CHECK (status IN ('searching', 'ended', 'cancelled')),
    created_at     timestamptz   NOT NULL DEFAULT now(),
    updated_at     timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX instant_booking_groups_recruiter_idx ON app.instant_booking_groups (recruiter_id, created_at DESC);

ALTER TABLE app.instant_jobs ADD COLUMN group_id app.object_id REFERENCES app.instant_booking_groups (id) ON DELETE CASCADE;
CREATE INDEX instant_jobs_group_idx ON app.instant_jobs (group_id) WHERE group_id IS NOT NULL;
-- Backstop: one worker never holds two places in the same booking
CREATE UNIQUE INDEX instant_jobs_group_worker_once ON app.instant_jobs (group_id, candidate_id)
    WHERE group_id IS NOT NULL AND candidate_id IS NOT NULL;

-- Keep Supabase's public API roles out, like every other table
ALTER TABLE app.instant_booking_groups ENABLE ROW LEVEL SECURITY;
