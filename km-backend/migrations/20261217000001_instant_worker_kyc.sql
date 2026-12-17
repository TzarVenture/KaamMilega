-- Instant Milega worker KYC. A worker sends a government ID (front and back), a selfie and, for
-- driving services, a driving licence; staff with workers.verify approve, reject or ask for a
-- resubmission. Only the last 4 digits of any ID number are stored. The photos are private
-- uploads (files collection in MongoDB, kinds kyc_document and kyc_selfie); this table keeps
-- their /api/files/{id} references.
--
-- Existing workers are NOT approved by this migration. The code keeps treating a user whose
-- verification_status is "verified" (set by hand, e.g. the test worker 8600166200 on 16 Dec 2026)
-- or who is an approved Expert as KYC level "full", without a row here. They still need a
-- driving licence submission for driving services.

-- What each service needs: basic (account checks only), full (ID + selfie + approval) or
-- full_driving_licence (full plus an approved driving licence). Every service today is a home
-- visit, so all start at full.
ALTER TABLE app.instant_services
    ADD COLUMN kyc_level text NOT NULL DEFAULT 'full'
        CHECK (kyc_level IN ('basic', 'full', 'full_driving_licence'));

-- One row per worker: their latest submission and its review. Every staff decision is also in
-- app.audit_log.
CREATE TABLE app.instant_worker_kyc (
    user_id          app.object_id PRIMARY KEY,
    -- pending and under_review wait for staff; expired is worked out from expires_at when read
    status           text        NOT NULL CHECK (status IN
                         ('pending', 'under_review', 'verified', 'rejected', 'resubmission_required')),
    id_type          text        NOT NULL CHECK (id_type IN ('aadhaar', 'pan', 'voter_id', 'passport', 'driving_licence')),
    id_last4         text        NOT NULL CHECK (id_last4 ~ '^[A-Z0-9]{4}$'),
    id_front_file    text        NOT NULL,
    id_back_file     text,
    selfie_file      text        NOT NULL,
    -- Driving licence, optional; needed for full_driving_licence services
    dl_last4         text        CHECK (dl_last4 ~ '^[A-Z0-9]{4}$'),
    dl_front_file    text,
    dl_back_file     text,
    dl_expires_on    date,
    -- Which checker made the first decision: manual (staff) today; digilocker or an aggregator later
    verifier         text        NOT NULL DEFAULT 'manual',
    submitted_at     timestamptz NOT NULL DEFAULT now(),
    reviewed_at      timestamptz,
    reviewed_by      app.object_id,
    reason           text,
    -- Set on approval: ID by default 2 years; the licence by its own date
    expires_at       timestamptz,
    dl_expires_at    timestamptz,
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CHECK (status <> 'verified' OR (reviewed_by IS NOT NULL AND expires_at IS NOT NULL)),
    CHECK (status NOT IN ('rejected', 'resubmission_required') OR reason IS NOT NULL),
    CHECK (dl_front_file IS NULL OR (dl_last4 IS NOT NULL AND dl_expires_on IS NOT NULL)),
    -- Nobody approves their own KYC
    CHECK (reviewed_by IS NULL OR reviewed_by <> user_id)
);
-- The staff review queue, oldest first per status
CREATE INDEX instant_worker_kyc_queue_idx ON app.instant_worker_kyc (status, submitted_at);

-- Keep Supabase's public API roles out, like every other table
ALTER TABLE app.instant_worker_kyc ENABLE ROW LEVEL SECURITY;
