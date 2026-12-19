-- Admin platform: taking someone off the admin team.
--
-- A staff member who left is first disabled, then "removed from the team". The row stays, so the
-- audit log and past decisions still name the person, but it drops out of the team list (a
-- Removed filter still shows it), frees the email for someone else, and the same mobile can be
-- invited again later (the invite brings this row back to active).

ALTER TABLE app.staff DROP CONSTRAINT staff_status_check;
ALTER TABLE app.staff ADD CONSTRAINT staff_status_check CHECK (status IN ('invited', 'active', 'disabled', 'removed'));
ALTER TABLE app.staff ADD COLUMN removed_at timestamptz;
ALTER TABLE app.staff ADD COLUMN removed_by uuid REFERENCES app.staff (id) ON DELETE SET NULL;
