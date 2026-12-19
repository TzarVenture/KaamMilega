-- Admin platform: staff kept apart from member accounts, and a team inbox for the admin area.
--
-- 1. A staff session can be opened with the SMS code alone, for staff who have no email yet,
--    while the email code is not required (staff_settings.login_required off). Such a session is
--    marked single_factor and stops counting as soon as the switch goes on.
-- 2. The admin area no longer shows the staff member's own member notifications. It has its own
--    inbox: one row per event in a work queue (a new KYC submission, a report, a dispute, a payout
--    request, ...). Each alert names the permission needed to act on it, and a staff member sees
--    only alerts their role allows. Read state is per staff member.

ALTER TABLE app.staff_sessions ADD COLUMN single_factor boolean NOT NULL DEFAULT false;

CREATE TABLE app.staff_alerts (
    id          bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    created_at  timestamptz NOT NULL DEFAULT now(),
    kind        text        NOT NULL,
    permission  text        NOT NULL REFERENCES app.staff_permissions (key) ON DELETE CASCADE,
    title       text        NOT NULL,
    body        text        NOT NULL DEFAULT '',
    -- an admin page path, such as /admin/worker-kyc
    link        text        NOT NULL DEFAULT '' CHECK (link = '' OR link LIKE '/admin%'),
    target_type text        NOT NULL DEFAULT '',
    target_id   text        NOT NULL DEFAULT ''
);
CREATE INDEX staff_alerts_created_idx ON app.staff_alerts (created_at DESC);
CREATE INDEX staff_alerts_permission_idx ON app.staff_alerts (permission, created_at DESC);

-- Alerts a staff member opened or marked read one by one, or removed from their own inbox
CREATE TABLE app.staff_alert_reads (
    staff_id  uuid        NOT NULL REFERENCES app.staff (id) ON DELETE CASCADE,
    alert_id  bigint      NOT NULL REFERENCES app.staff_alerts (id) ON DELETE CASCADE,
    read_at   timestamptz NOT NULL DEFAULT now(),
    dismissed boolean     NOT NULL DEFAULT false,
    PRIMARY KEY (staff_id, alert_id)
);

-- "Mark all as read": every alert up to this time counts as read for this staff member
ALTER TABLE app.staff ADD COLUMN alerts_read_before timestamptz;

ALTER TABLE app.staff_alerts ENABLE ROW LEVEL SECURITY;
ALTER TABLE app.staff_alert_reads ENABLE ROW LEVEL SECURITY;
