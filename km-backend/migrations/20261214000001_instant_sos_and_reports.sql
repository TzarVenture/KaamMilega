-- Instant Milega safety (G13): SOS alerts sent during a live booking, and problem reports about
-- a booking (payment problems stay in wallet disputes). Support follows up on both.

-- An SOS from the hirer or the worker, with where they were when they pressed it
CREATE TABLE app.instant_sos_alerts (
    id          app.object_id PRIMARY KEY,
    job_id      app.object_id NOT NULL REFERENCES app.instant_jobs (id) ON DELETE CASCADE,
    user_id     app.object_id NOT NULL,
    role        text          NOT NULL CHECK (role IN ('hirer', 'worker')),
    lat         double precision CHECK (lat BETWEEN -90 AND 90),
    lng         double precision CHECK (lng BETWEEN -180 AND 180),
    note        text          NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    status      text          NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved')),
    created_at  timestamptz   NOT NULL DEFAULT now(),
    resolved_at timestamptz
);
-- The 2-minute limit per person per booking, and support's open list
CREATE INDEX instant_sos_alerts_job_user_idx ON app.instant_sos_alerts (job_id, user_id, created_at DESC);
CREATE INDEX instant_sos_alerts_open_idx ON app.instant_sos_alerts (created_at DESC) WHERE status = 'open';

-- A problem with a booking (not payment), from either side
CREATE TABLE app.instant_booking_reports (
    id          app.object_id PRIMARY KEY,
    job_id      app.object_id NOT NULL REFERENCES app.instant_jobs (id) ON DELETE CASCADE,
    user_id     app.object_id NOT NULL,
    role        text          NOT NULL CHECK (role IN ('hirer', 'worker')),
    reason      text          NOT NULL
        CHECK (reason IN ('worker_no_show', 'late', 'behaviour', 'damage', 'safety', 'quality', 'other')),
    details     text          NOT NULL DEFAULT '' CHECK (char_length(details) <= 1000),
    status      text          NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved')),
    created_at  timestamptz   NOT NULL DEFAULT now(),
    resolved_at timestamptz
);
-- One open report per person per booking
CREATE UNIQUE INDEX instant_booking_reports_one_open ON app.instant_booking_reports (job_id, user_id) WHERE status = 'open';
-- A person's own reports, newest first
CREATE INDEX instant_booking_reports_user_idx ON app.instant_booking_reports (user_id, id DESC);
CREATE INDEX instant_booking_reports_open_idx ON app.instant_booking_reports (created_at DESC) WHERE status = 'open';

-- Keep Supabase's public API roles out, like every other table
ALTER TABLE app.instant_sos_alerts ENABLE ROW LEVEL SECURITY;
ALTER TABLE app.instant_booking_reports ENABLE ROW LEVEL SECURITY;
