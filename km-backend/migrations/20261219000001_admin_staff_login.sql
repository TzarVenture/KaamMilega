-- Admin platform, phase A02: staff invites and the staff sign-in (SMS code, then email code).
--
-- A staff member joins through a 48 h email invite and signs in with two codes. Each sign-in is a
-- staff session that ends after 30 min without use or 12 h at most. Super admin can end any
-- session at once. The "login required" switch decides whether admin pages still accept the
-- ordinary user sign-in; it stays off until every staff member has used the new sign-in once.

-- One row per invite. The link carries a random token; only its SHA-256 hash is stored, so the
-- table never holds a working link. An invite is used once (accepted_at) and dies after 48 h.
CREATE TABLE app.staff_invites (
    id                uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    email             text        NOT NULL CHECK (email = lower(email) AND email LIKE '%@%'),
    name              text        NOT NULL DEFAULT '',
    role_id           uuid        NOT NULL REFERENCES app.staff_roles (id) ON DELETE CASCADE,
    token_hash        text        NOT NULL UNIQUE,
    expires_at        timestamptz NOT NULL,
    accepted_at       timestamptz,
    accepted_staff_id uuid        REFERENCES app.staff (id) ON DELETE SET NULL,
    revoked_at        timestamptz,
    invited_by        uuid        REFERENCES app.staff (id) ON DELETE SET NULL,
    created_at        timestamptz NOT NULL DEFAULT now()
);
-- At most one open invite per email (a resend replaces the token on the same row)
CREATE UNIQUE INDEX staff_invites_open_email_idx ON app.staff_invites (email)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

-- One row per staff sign-in. The staff cookie names the row; the server checks it on every admin
-- request and refuses it once revoked, idle for 30 min or past expires_at (created + 12 h).
CREATE TABLE app.staff_sessions (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    staff_id     uuid        NOT NULL REFERENCES app.staff (id) ON DELETE CASCADE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    revoked_at   timestamptz,
    ip           text        NOT NULL DEFAULT '',
    user_agent   text        NOT NULL DEFAULT '',
    device_hash  text        NOT NULL DEFAULT ''
);
CREATE INDEX staff_sessions_staff_idx ON app.staff_sessions (staff_id, created_at DESC);

-- A sign-in or join in progress: first an SMS code to the mobile, then an email code. Codes are
-- stored as keyed hashes. Five wrong codes lock the attempt; the person starts again. A number that is
-- not staff gets a 'decoy' row with no code that can match (and no SMS), so cooldown, lockout and
-- expiry look the same for every number.
CREATE TABLE app.staff_login_challenges (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    purpose         text        NOT NULL CHECK (purpose IN ('login', 'join', 'decoy')),
    staff_id        uuid        REFERENCES app.staff (id) ON DELETE CASCADE,
    invite_id       uuid        REFERENCES app.staff_invites (id) ON DELETE CASCADE,
    mobile          text        NOT NULL,
    email           text        NOT NULL DEFAULT '',
    step            text        NOT NULL DEFAULT 'sms' CHECK (step IN ('sms', 'email', 'done', 'locked')),
    code_hash       text        NOT NULL,
    code_expires_at timestamptz NOT NULL,
    attempts        int         NOT NULL DEFAULT 0,
    expires_at      timestamptz NOT NULL,
    ip              text        NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now(),
    CHECK ((purpose = 'login' AND staff_id IS NOT NULL) OR (purpose = 'join' AND invite_id IS NOT NULL)
           OR (purpose = 'decoy' AND staff_id IS NULL AND invite_id IS NULL))
);
CREATE INDEX staff_login_challenges_mobile_idx ON app.staff_login_challenges (mobile, created_at DESC);

-- Devices a staff member has signed in from (a random cookie, stored hashed). A sign-in from a
-- device not on the list emails Super admin.
CREATE TABLE app.staff_known_devices (
    staff_id    uuid        NOT NULL REFERENCES app.staff (id) ON DELETE CASCADE,
    device_hash text        NOT NULL,
    first_seen  timestamptz NOT NULL DEFAULT now(),
    last_seen   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (staff_id, device_hash)
);

-- Team-wide sign-in settings: a single row.
CREATE TABLE app.staff_settings (
    id             boolean     PRIMARY KEY DEFAULT true CHECK (id),
    -- on: admin pages accept only the staff sign-in; off: the ordinary admin sign-in still works
    login_required boolean     NOT NULL DEFAULT false,
    updated_by     uuid        REFERENCES app.staff (id) ON DELETE SET NULL,
    updated_at     timestamptz NOT NULL DEFAULT now()
);
INSERT INTO app.staff_settings (id) VALUES (true);

-- Keep Supabase's public API roles out, like every other table
ALTER TABLE app.staff_invites ENABLE ROW LEVEL SECURITY;
ALTER TABLE app.staff_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE app.staff_login_challenges ENABLE ROW LEVEL SECURITY;
ALTER TABLE app.staff_known_devices ENABLE ROW LEVEL SECURITY;
ALTER TABLE app.staff_settings ENABLE ROW LEVEL SECURITY;
