-- Admin platform, phase A01: staff roles with permissions, and the audit log.
--
-- Every admin route now needs a permission (area.action). Each staff member has one role; a role
-- is a set of permissions. The six roles below are templates Super admin can later change (all but
-- Super admin itself, which always has every permission, in code).
--
-- Today's admins become Super admin automatically: the server adds a staff row for every user
-- with the "admin" role when it starts, and for any admin it meets without one.

CREATE TABLE app.staff_roles (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    key         text        NOT NULL UNIQUE CHECK (key ~ '^[a-z][a-z0-9_]{1,40}$'),
    name        text        NOT NULL,
    description text        NOT NULL DEFAULT '',
    -- the six templates below; they can't be deleted
    is_system   boolean     NOT NULL DEFAULT false,
    created_by  app.object_id,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- Every permission the code knows (internal/access/permissions.go keeps the same list)
CREATE TABLE app.staff_permissions (
    key        text PRIMARY KEY CHECK (key ~ '^[a-z]+\.[a-z_]+$'),
    group_name text NOT NULL,
    label      text NOT NULL
);

CREATE TABLE app.staff_role_permissions (
    role_id        uuid NOT NULL REFERENCES app.staff_roles (id) ON DELETE CASCADE,
    permission_key text NOT NULL REFERENCES app.staff_permissions (key) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_key)
);

-- One row per staff member. user_id is their Kaam Milega account (Mongo users._id). Email is
-- optional for now: today's admins may not have one; staff sign-in (phase A02) will need it.
CREATE TABLE app.staff (
    id            uuid          PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       app.object_id NOT NULL UNIQUE,
    name          text          NOT NULL DEFAULT '',
    email         text          UNIQUE,
    mobile        text          NOT NULL DEFAULT '',
    status        text          NOT NULL DEFAULT 'active' CHECK (status IN ('invited', 'active', 'disabled')),
    role_id       uuid          NOT NULL REFERENCES app.staff_roles (id) ON DELETE RESTRICT,
    invited_by    uuid          REFERENCES app.staff (id) ON DELETE SET NULL,
    created_at    timestamptz   NOT NULL DEFAULT now(),
    last_login_at timestamptz
);
CREATE INDEX staff_role_idx ON app.staff (role_id);

-- Every admin change, every denied attempt and every sensitive view. Append-only: the server can
-- add and read rows but never change or delete them (grants below). Rows older than one year are
-- removed only through app.purge_audit_log().
CREATE TABLE app.audit_log (
    id          bigint        GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at          timestamptz   NOT NULL DEFAULT now(),
    staff_id    uuid,
    user_id     app.object_id,
    role_key    text          NOT NULL DEFAULT '',
    -- for example "PATCH /api/admin/users/:id", "user.roles_change" or "access.denied"
    action      text          NOT NULL,
    permission  text          NOT NULL DEFAULT '',
    method      text          NOT NULL DEFAULT '',
    path        text          NOT NULL DEFAULT '',
    target_type text          NOT NULL DEFAULT '',
    target_id   text          NOT NULL DEFAULT '',
    before      jsonb,
    after       jsonb,
    reason      text          NOT NULL DEFAULT '',
    ip          text          NOT NULL DEFAULT '',
    user_agent  text          NOT NULL DEFAULT ''
);
CREATE INDEX audit_log_at_idx ON app.audit_log (at DESC);
CREATE INDEX audit_log_staff_idx ON app.audit_log (staff_id, at DESC);
CREATE INDEX audit_log_target_idx ON app.audit_log (target_type, target_id, at DESC);

-- Keep Supabase's public API roles out, like every other table
ALTER TABLE app.staff_roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE app.staff_permissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE app.staff_role_permissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE app.staff ENABLE ROW LEVEL SECURITY;
ALTER TABLE app.audit_log ENABLE ROW LEVEL SECURITY;

-- The server may only add and read audit rows (new tables otherwise get UPDATE and DELETE too)
REVOKE ALL ON app.audit_log FROM km_app;
GRANT SELECT, INSERT ON app.audit_log TO km_app;

-- One-year retention. Runs with the owner's rights, so the server can call it without being able
-- to delete any other audit row. The cutoff is fixed: no argument can widen it.
CREATE FUNCTION app.purge_audit_log() RETURNS bigint
    LANGUAGE sql
    SECURITY DEFINER
    SET search_path = pg_catalog
AS $$
    WITH gone AS (
        DELETE FROM app.audit_log WHERE at < now() - interval '1 year' RETURNING 1
    )
    SELECT count(*) FROM gone;
$$;
REVOKE ALL ON FUNCTION app.purge_audit_log() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app.purge_audit_log() TO km_app;

-- The permission list
INSERT INTO app.staff_permissions (key, group_name, label) VALUES
    ('dashboard.view',     'General',   'See the dashboard'),
    ('users.view',         'Users',     'See users'),
    ('users.edit',         'Users',     'Fix user profiles'),
    ('users.suspend',      'Users',     'Suspend users'),
    ('users.export',       'Users',     'Download CSV exports'),
    ('staff.manage',       'Team',      'Invite, disable and sign out staff'),
    ('roles.manage',       'Team',      'Change roles and user roles'),
    ('audit.view',         'Team',      'Read the audit log'),
    ('companies.verify',   'Verification', 'Manage and verify companies'),
    ('credentials.verify', 'Verification', 'Check certificates and police verifications'),
    ('experts.approve',    'Verification', 'Approve experts'),
    ('workers.verify',     'Verification', 'Verify Instant workers'),
    ('workers.block',      'Verification', 'Block Instant workers'),
    ('jobs.moderate',      'Moderation', 'Moderate job posts'),
    ('reports.view',       'Moderation', 'See post, story, chat and session reports'),
    ('reports.moderate',   'Moderation', 'Decide post, story, chat and session reports'),
    ('catalog.manage',     'Catalog',   'Manage skills, cities, services, rates and areas'),
    ('content.manage',     'Content',   'Manage questions, learn videos, testimonials, events and policies'),
    ('ads.manage',         'Content',   'Manage ads, ad packages and recruiter ads'),
    ('settings.manage',    'Settings',  'Change app settings and send SMS'),
    ('bookings.view',      'Instant',   'See live bookings'),
    ('bookings.act',       'Instant',   'Reassign, cancel and call on bookings'),
    ('cases.view',         'Cases',     'See support cases'),
    ('cases.work',         'Cases',     'Reply to, note and resolve cases'),
    ('cases.assign',       'Cases',     'Assign cases'),
    ('sos.handle',         'Cases',     'Handle SOS alerts'),
    ('payments.view',      'Money',     'See payments and wallets'),
    ('refunds.request',    'Money',     'Refund payments'),
    ('refunds.approve',    'Money',     'Approve large refunds'),
    ('payouts.manage',     'Money',     'Withdrawals, referral payouts and top-up refunds'),
    ('bank.reveal',        'Money',     'See full bank account numbers'),
    ('disputes.resolve',   'Money',     'Resolve wallet disputes and cash not paid'),
    ('finance.config',     'Money',     'Coupons, recruiter plans and referral rules');

-- The six role templates
INSERT INTO app.staff_roles (key, name, description, is_system) VALUES
    ('super_admin',       'Super admin',       'Everything, including team, roles and the audit log', true),
    ('ops_manager',       'Ops manager',       'Runs day-to-day operations', true),
    ('support_agent',     'Support agent',     'Helps users and works support cases', true),
    ('kyc_agent',         'Verification (KYC)', 'Checks companies, credentials, experts and workers', true),
    ('finance',           'Finance',           'Payments, refunds, payouts and money settings', true),
    ('content_moderator', 'Content moderator', 'Reports, job posts, ads and content', true);

-- Super admin gets every permission (the code also grants it everything regardless)
INSERT INTO app.staff_role_permissions (role_id, permission_key)
SELECT r.id, p.key FROM app.staff_roles r CROSS JOIN app.staff_permissions p WHERE r.key = 'super_admin';

-- The other templates, from the plan's permission matrix
INSERT INTO app.staff_role_permissions (role_id, permission_key)
SELECT r.id, m.perm
FROM (VALUES
    ('dashboard.view',     ARRAY['ops_manager', 'support_agent', 'kyc_agent', 'finance', 'content_moderator']),
    ('users.view',         ARRAY['ops_manager', 'support_agent', 'kyc_agent', 'finance', 'content_moderator']),
    ('users.edit',         ARRAY['ops_manager', 'support_agent']),
    ('users.suspend',      ARRAY['ops_manager', 'content_moderator']),
    ('users.export',       ARRAY['ops_manager', 'finance']),
    ('companies.verify',   ARRAY['ops_manager', 'kyc_agent']),
    ('credentials.verify', ARRAY['ops_manager', 'kyc_agent']),
    ('experts.approve',    ARRAY['ops_manager', 'kyc_agent']),
    ('workers.verify',     ARRAY['ops_manager', 'kyc_agent']),
    ('workers.block',      ARRAY['ops_manager', 'kyc_agent']),
    ('jobs.moderate',      ARRAY['ops_manager', 'content_moderator']),
    ('reports.view',       ARRAY['ops_manager', 'support_agent', 'content_moderator']),
    ('reports.moderate',   ARRAY['ops_manager', 'content_moderator']),
    ('catalog.manage',     ARRAY['ops_manager']),
    ('content.manage',     ARRAY['content_moderator']),
    ('ads.manage',         ARRAY['ops_manager', 'content_moderator']),
    ('bookings.view',      ARRAY['ops_manager', 'support_agent', 'kyc_agent', 'finance']),
    ('bookings.act',       ARRAY['ops_manager', 'support_agent']),
    ('cases.view',         ARRAY['ops_manager', 'support_agent', 'kyc_agent', 'finance', 'content_moderator']),
    ('cases.work',         ARRAY['ops_manager', 'support_agent', 'kyc_agent', 'finance', 'content_moderator']),
    ('cases.assign',       ARRAY['ops_manager']),
    ('sos.handle',         ARRAY['ops_manager', 'support_agent']),
    ('payments.view',      ARRAY['ops_manager', 'support_agent', 'finance']),
    ('refunds.request',    ARRAY['ops_manager', 'support_agent', 'finance']),
    ('refunds.approve',    ARRAY['finance']),
    ('payouts.manage',     ARRAY['finance']),
    ('bank.reveal',        ARRAY['finance']),
    ('disputes.resolve',   ARRAY['ops_manager', 'support_agent', 'finance']),
    ('finance.config',     ARRAY['finance'])
) AS m (perm, roles)
CROSS JOIN LATERAL unnest(m.roles) AS rk (role_key)
JOIN app.staff_roles r ON r.key = rk.role_key;
