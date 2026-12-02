-- Instant Milega one-at-a-time offers (2 Dec 2026): a new booking is offered to the best free
-- worker nearby, who has 60 seconds to accept or decline, then to the next one. After a few
-- workers it opens to everyone nearby, as before. The state lives here, not in server memory,
-- so a restart or deploy never loses an offer.

-- queue: offered to one worker at a time. open: any nearby free worker can accept.
-- Bookings made before this change stay open, so nothing in progress changes behaviour.
ALTER TABLE app.instant_jobs
    ADD COLUMN offer_mode       text          NOT NULL DEFAULT 'open' CHECK (offer_mode IN ('queue', 'open')),
    ADD COLUMN offered_to       app.object_id,
    ADD COLUMN offer_expires_at timestamptz,
    ADD COLUMN offers_made      integer       NOT NULL DEFAULT 0 CHECK (offers_made >= 0),
    -- the hirer's search radius, so later offers look as far as the first one
    ADD COLUMN search_radius_m  integer       NOT NULL DEFAULT 5000 CHECK (search_radius_m BETWEEN 1000 AND 10000);

-- Bookings whose current offer runs out, for the background worker that moves offers on
CREATE INDEX instant_jobs_offer_due ON app.instant_jobs (offer_expires_at)
    WHERE status = 'DISPATCHING' AND offer_mode = 'queue';

-- Every offer made: a worker is never offered the same booking twice
CREATE TABLE app.instant_job_offers (
    job_id     app.object_id NOT NULL REFERENCES app.instant_jobs (id) ON DELETE CASCADE,
    worker_id  app.object_id NOT NULL,
    offered_at timestamptz   NOT NULL DEFAULT now(),
    expires_at timestamptz   NOT NULL,
    outcome    text          NOT NULL DEFAULT 'pending'
        CHECK (outcome IN ('pending', 'accepted', 'declined', 'expired', 'withdrawn')),
    decided_at timestamptz,
    PRIMARY KEY (job_id, worker_id)
);
-- The live offer a worker holds (at most one at a time)
CREATE INDEX instant_jobs_offered_to ON app.instant_jobs (offered_to) WHERE status = 'DISPATCHING';

-- Keep Supabase's public API roles out, like every other table (also the rate card from 1 Dec)
ALTER TABLE app.instant_job_offers ENABLE ROW LEVEL SECURITY;
ALTER TABLE app.instant_services ENABLE ROW LEVEL SECURITY;
