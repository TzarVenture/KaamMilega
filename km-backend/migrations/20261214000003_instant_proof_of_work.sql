-- Instant Milega proof of work (client items C01-C04): the worker's arrival is checked against the
-- booking's pin by GPS, and the worker adds photos at the address that the hirer sees.

-- Where the worker was when they tapped "I've arrived". Old apps send no position: then the
-- columns stay NULL and location_verified false.
ALTER TABLE app.instant_jobs
    ADD COLUMN arrival_lat        double precision,
    ADD COLUMN arrival_lng        double precision,
    ADD COLUMN arrival_accuracy_m double precision,
    ADD COLUMN arrival_distance_m double precision,
    ADD COLUMN location_verified  boolean NOT NULL DEFAULT false;

-- Photos a worker took at the booking's address. The file is in the private bucket under
-- storage_key; people only get short-lived links. Deleted after 90 days.
CREATE TABLE app.instant_job_photos (
    id          app.object_id    PRIMARY KEY,
    -- RESTRICT: a booking with photos can only be deleted once its photos (and their files) are
    -- gone, so a cleanup can never leave files in the bucket with no row pointing at them
    job_id      app.object_id    NOT NULL REFERENCES app.instant_jobs (id) ON DELETE RESTRICT,
    worker_id   app.object_id    NOT NULL,
    storage_key text             NOT NULL,
    content_type text            NOT NULL CHECK (content_type IN ('image/jpeg', 'image/png')),
    size_bytes  integer          NOT NULL CHECK (size_bytes > 0),
    lat         double precision NOT NULL,
    lng         double precision NOT NULL,
    distance_m  double precision NOT NULL,
    taken_at    timestamptz      NOT NULL,
    created_at  timestamptz      NOT NULL DEFAULT now(),
    -- set once the hirer has been told about the photo (uploads close together share one push)
    notified_at timestamptz
);
CREATE INDEX instant_job_photos_job_idx ON app.instant_job_photos (job_id, created_at);
CREATE INDEX instant_job_photos_unnotified_idx ON app.instant_job_photos (job_id) WHERE notified_at IS NULL;
CREATE INDEX instant_job_photos_age_idx ON app.instant_job_photos (created_at);

-- Keep Supabase's public API roles out, like every other table
ALTER TABLE app.instant_job_photos ENABLE ROW LEVEL SECURITY;
