package staff

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"km-backend/internal/access"
	"km-backend/internal/common/apperr"

	"gorm.io/gorm"
)

// Phase A02 storage: staff sessions, sign-in challenges, invites, known devices, the "login
// required" switch, and the team list.

// ─── Sessions ────────────────────────────────────────────────────────────────

// sessionTouchEvery limits the last-use update to one write a minute per session.
const sessionTouchEvery = time.Minute

// CreateSession starts a staff session that ends at expires.
func (r *Repository) CreateSession(ctx context.Context, staffID, ip, userAgent, deviceHash string, expires time.Time, singleFactor bool) (string, error) {
	var id string
	err := r.pg.DB.WithContext(ctx).Raw(`
		INSERT INTO staff_sessions (staff_id, expires_at, ip, user_agent, device_hash, single_factor)
		VALUES (?, ?, ?, ?, ?, ?) RETURNING id`, staffID, expires, ip, userAgent, deviceHash, singleFactor).Scan(&id).Error
	return id, err
}

// RevokeSingleFactorSessions ends every open session opened with the SMS code alone (when the
// email code becomes required).
func (r *Repository) RevokeSingleFactorSessions(ctx context.Context) (int64, error) {
	res := r.pg.DB.WithContext(ctx).Exec(`
		UPDATE staff_sessions SET revoked_at = now() WHERE single_factor AND revoked_at IS NULL AND expires_at > now()`)
	return res.RowsAffected, res.Error
}

// CheckSession is the access.SessionChecker: the session must be unrevoked, used within the last
// 30 min, inside its 12 h, and its staff member active; a single-code session also ends once the
// email code is required. It refreshes the last use.
func (r *Repository) CheckSession(ctx context.Context, sessionID string) (access.StaffSession, error) {
	var row struct {
		ID, StaffID, UserID, Status string
		LastSeenAt, ExpiresAt       time.Time
		Revoked                     bool
	}
	err := r.pg.DB.WithContext(ctx).Raw(`
		SELECT ss.id, ss.staff_id, s.user_id, s.status, ss.last_seen_at, ss.expires_at,
			(ss.revoked_at IS NOT NULL OR (ss.single_factor AND COALESCE(st.login_required, false))) AS revoked
		FROM staff_sessions ss JOIN staff s ON s.id = ss.staff_id
		LEFT JOIN staff_settings st ON st.id
		WHERE ss.id::text = ?`, sessionID).Scan(&row).Error
	if err != nil {
		return access.StaffSession{}, err
	}
	now := time.Now()
	if row.ID == "" || row.Revoked || row.Status != "active" || !now.Before(row.ExpiresAt) ||
		now.Sub(row.LastSeenAt) > access.StaffIdleLimit {
		return access.StaffSession{}, access.ErrStaffSessionEnded
	}
	if now.Sub(row.LastSeenAt) > sessionTouchEvery {
		if err := r.pg.DB.WithContext(ctx).Exec(`UPDATE staff_sessions SET last_seen_at = now() WHERE id = ?`, row.ID).Error; err != nil {
			return access.StaffSession{}, err
		}
	}
	return access.StaffSession{ID: row.ID, StaffID: row.StaffID, UserID: row.UserID}, nil
}

// SessionInfo is a session as the staff page shows it.
type SessionInfo struct {
	ID         string     `json:"id"`
	StaffID    string     `json:"staff_id"`
	CreatedAt  time.Time  `json:"created_at"`
	LastSeenAt time.Time  `json:"last_seen_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	IP         string     `json:"ip"`
	UserAgent  string     `json:"user_agent"`
	// SingleFactor: opened with the SMS code alone (no email on the account yet)
	SingleFactor bool `json:"single_factor"`
	Active       bool `json:"active"`
}

// SessionByID returns one session (for the "current session" view), or nil.
func (r *Repository) SessionByID(ctx context.Context, id string) (*SessionInfo, error) {
	var rows []SessionInfo
	err := r.pg.DB.WithContext(ctx).Raw(`
		SELECT id, staff_id, created_at, last_seen_at, expires_at, revoked_at, ip, user_agent, single_factor FROM staff_sessions
		WHERE id::text = ?`, id).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	markActive(rows)
	return &rows[0], nil
}

// ListSessions returns a staff member's last 20 sessions, newest first.
func (r *Repository) ListSessions(ctx context.Context, staffID string) ([]SessionInfo, error) {
	rows := []SessionInfo{}
	err := r.pg.DB.WithContext(ctx).Raw(`
		SELECT id, staff_id, created_at, last_seen_at, expires_at, revoked_at, ip, user_agent, single_factor FROM staff_sessions
		WHERE staff_id = ? ORDER BY created_at DESC LIMIT 20`, staffID).Scan(&rows).Error
	markActive(rows)
	return rows, err
}

func markActive(rows []SessionInfo) {
	now := time.Now()
	for i := range rows {
		s := &rows[i]
		s.Active = s.RevokedAt == nil && now.Before(s.ExpiresAt) && now.Sub(s.LastSeenAt) <= access.StaffIdleLimit
	}
}

// RevokeSession ends one session and says which staff member it belonged to ("" when unknown).
func (r *Repository) RevokeSession(ctx context.Context, id string) (string, error) {
	var staffID string
	err := r.pg.DB.WithContext(ctx).Raw(`
		UPDATE staff_sessions SET revoked_at = COALESCE(revoked_at, now()) WHERE id::text = ? RETURNING staff_id`, id).Scan(&staffID).Error
	return staffID, err
}

// RevokeStaffSessions ends every open session of a staff member and says how many.
func (r *Repository) RevokeStaffSessions(ctx context.Context, staffID string) (int64, error) {
	res := r.pg.DB.WithContext(ctx).Exec(`
		UPDATE staff_sessions SET revoked_at = now() WHERE staff_id = ? AND revoked_at IS NULL AND expires_at > now()`, staffID)
	return res.RowsAffected, res.Error
}

// MarkSignedIn records a finished staff sign-in (the switch checks every staff member has one).
func (r *Repository) MarkSignedIn(ctx context.Context, staffID, mobile string) error {
	return r.pg.DB.WithContext(ctx).Exec(`
		UPDATE staff SET last_login_at = now(), mobile = CASE WHEN ? = '' THEN mobile ELSE ? END WHERE id = ?`,
		mobile, mobile, staffID).Error
}

// ─── Known devices ───────────────────────────────────────────────────────────

// RememberDevice records a device and reports whether it was new for this staff member.
func (r *Repository) RememberDevice(ctx context.Context, staffID, deviceHash string) (bool, error) {
	var inserted []string
	err := r.pg.DB.WithContext(ctx).Raw(`
		INSERT INTO staff_known_devices (staff_id, device_hash) VALUES (?, ?)
		ON CONFLICT (staff_id, device_hash) DO UPDATE SET last_seen = now()
		RETURNING CASE WHEN xmax = 0 THEN 'new' ELSE 'known' END`, staffID, deviceHash).Scan(&inserted).Error
	return len(inserted) == 1 && inserted[0] == "new", err
}

// ─── Sign-in challenges ──────────────────────────────────────────────────────

type challenge struct {
	ID            string
	Purpose       string
	StaffID       sql.NullString
	InviteID      sql.NullString
	Mobile        string
	Email         string
	Step          string
	CodeHash      string
	CodeExpiresAt time.Time
	Attempts      int
	ExpiresAt     time.Time
	CreatedAt     time.Time
}

func (r *Repository) createChallenge(ctx context.Context, ch challenge) (string, error) {
	var id string
	err := r.pg.DB.WithContext(ctx).Raw(`
		INSERT INTO staff_login_challenges (purpose, staff_id, invite_id, mobile, email, code_hash, code_expires_at, expires_at, ip)
		VALUES (?, NULLIF(?, '')::uuid, NULLIF(?, '')::uuid, ?, ?, ?, ?, ?, '') RETURNING id`,
		ch.Purpose, ch.StaffID.String, ch.InviteID.String, ch.Mobile, ch.Email, ch.CodeHash, ch.CodeExpiresAt, ch.ExpiresAt).Scan(&id).Error
	return id, err
}

func (r *Repository) getChallenge(ctx context.Context, id string) (*challenge, error) {
	var rows []challenge
	err := r.pg.DB.WithContext(ctx).Raw(`
		SELECT id, purpose, staff_id::text AS staff_id, invite_id::text AS invite_id, mobile, email, step, code_hash,
			code_expires_at, attempts, expires_at, created_at
		FROM staff_login_challenges WHERE id::text = ?`, id).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// recentChallenges says when the last code went to this mobile and how many went in the last hour.
func (r *Repository) recentChallenges(ctx context.Context, mobile string) (last *challenge, lastHour int64, err error) {
	var rows []challenge
	if err = r.pg.DB.WithContext(ctx).Raw(`
		SELECT id, purpose, staff_id::text AS staff_id, invite_id::text AS invite_id, mobile, email, step, code_hash,
			code_expires_at, attempts, expires_at, created_at
		FROM staff_login_challenges WHERE mobile = ? ORDER BY created_at DESC LIMIT 1`, mobile).Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	if len(rows) > 0 {
		last = &rows[0]
	}
	err = r.pg.DB.WithContext(ctx).Raw(`
		SELECT count(*) FROM staff_login_challenges WHERE mobile = ? AND created_at > now() - interval '1 hour'`, mobile).Scan(&lastHour).Error
	return last, lastHour, err
}

// wrongCode counts a wrong code and locks the challenge on the last allowed try. It reports
// whether the challenge is now locked.
func (r *Repository) wrongCode(ctx context.Context, id string, maxAttempts int) (bool, error) {
	var step string
	err := r.pg.DB.WithContext(ctx).Raw(`
		UPDATE staff_login_challenges
		SET attempts = attempts + 1, step = CASE WHEN attempts + 1 >= ? THEN 'locked' ELSE step END
		WHERE id = ? RETURNING step`, maxAttempts, id).Scan(&step).Error
	return step == "locked", err
}

// advanceToEmail moves a challenge from the SMS step to the email step with a new code. Only one
// request can do it (a double submit of the same SMS code loses).
func (r *Repository) advanceToEmail(ctx context.Context, id, email, codeHash string, codeExpires time.Time) (bool, error) {
	res := r.pg.DB.WithContext(ctx).Exec(`
		UPDATE staff_login_challenges SET step = 'email', email = ?, code_hash = ?, code_expires_at = ?, attempts = 0
		WHERE id = ? AND step = 'sms'`, email, codeHash, codeExpires, id)
	return res.RowsAffected == 1, res.Error
}

// finishChallenge uses up a challenge at the email step (or the SMS step for the no-email
// fallback). Only one request wins.
func finishChallenge(tx *gorm.DB, id, fromStep string) (bool, error) {
	res := tx.Exec(`UPDATE staff_login_challenges SET step = 'done' WHERE id = ? AND step = ?`, id, fromStep)
	return res.RowsAffected == 1, res.Error
}

// ─── Team ────────────────────────────────────────────────────────────────────

// Member is one staff member as the staff page shows it.
type Member struct {
	ID             string     `json:"id"`
	UserID         string     `json:"user_id"`
	Name           string     `json:"name"`
	Email          string     `json:"email"`
	Mobile         string     `json:"mobile"`
	Status         string     `json:"status"`
	RoleID         string     `json:"role_id"`
	RoleKey        string     `json:"role_key"`
	RoleName       string     `json:"role_name"`
	InvitedBy      string     `json:"invited_by,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	LastLoginAt    *time.Time `json:"last_login_at,omitempty"`
	ActiveSessions int        `json:"active_sessions"`
	// RemovedAt: taken off the team (status "removed"); the row stays for the audit trail
	RemovedAt *time.Time `json:"removed_at,omitempty"`
}

const memberSelect = `
	SELECT s.id, s.user_id, s.name, COALESCE(s.email, '') AS email, s.mobile, s.status, s.role_id,
		r.key AS role_key, r.name AS role_name, COALESCE(s.invited_by::text, '') AS invited_by, s.created_at, s.last_login_at, s.removed_at,
		(SELECT count(*) FROM staff_sessions ss WHERE ss.staff_id = s.id AND ss.revoked_at IS NULL
			AND ss.expires_at > now() AND ss.last_seen_at > now() - interval '30 minutes') AS active_sessions
	FROM staff s JOIN staff_roles r ON r.id = s.role_id`

// ListMembers returns the whole team: active first, then invited, disabled and removed, by name.
func (r *Repository) ListMembers(ctx context.Context) ([]Member, error) {
	rows := []Member{}
	err := r.pg.DB.WithContext(ctx).Raw(memberSelect + `
		ORDER BY CASE s.status WHEN 'active' THEN 0 WHEN 'invited' THEN 1 WHEN 'disabled' THEN 2 ELSE 3 END, lower(s.name), s.created_at`).Scan(&rows).Error
	return rows, err
}

// MemberByID returns one staff member, or nil.
func (r *Repository) MemberByID(ctx context.Context, id string) (*Member, error) {
	return r.memberWhere(ctx, `s.id::text = ?`, id)
}

// MemberByUserID returns the staff member for an account, or nil.
func (r *Repository) MemberByUserID(ctx context.Context, userID string) (*Member, error) {
	return r.memberWhere(ctx, `s.user_id = ?`, userID)
}

func (r *Repository) memberWhere(ctx context.Context, cond string, arg any) (*Member, error) {
	var rows []Member
	if err := r.pg.DB.WithContext(ctx).Raw(memberSelect+` WHERE `+cond, arg).Scan(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// EmailInUse reports whether a staff member (other than exceptID) already has this email.
func (r *Repository) EmailInUse(ctx context.Context, email, exceptID string) (bool, error) {
	var n int64
	err := r.pg.DB.WithContext(ctx).Raw(`SELECT count(*) FROM staff WHERE lower(email) = ? AND id::text <> ?`, email, exceptID).Scan(&n).Error
	return n > 0, err
}

// Role is a staff role with its permissions.
type Role struct {
	ID          string              `json:"id"`
	Key         string              `json:"key"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Perms       []access.Permission `json:"permissions"`
}

// Roles returns every role with its permissions, in the order the templates were made.
func (r *Repository) Roles(ctx context.Context) ([]Role, error) {
	var rows []struct {
		ID, Key, Name, Description string
		Perm                       sql.NullString
	}
	err := r.pg.DB.WithContext(ctx).Raw(`
		SELECT r.id, r.key, r.name, r.description, rp.permission_key AS perm
		FROM staff_roles r LEFT JOIN staff_role_permissions rp ON rp.role_id = r.id
		ORDER BY r.created_at, r.key, rp.permission_key`).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := []Role{}
	for _, row := range rows {
		if len(out) == 0 || out[len(out)-1].ID != row.ID {
			out = append(out, Role{ID: row.ID, Key: row.Key, Name: row.Name, Description: row.Description, Perms: []access.Permission{}})
		}
		if row.Perm.Valid {
			out[len(out)-1].Perms = append(out[len(out)-1].Perms, access.Permission(row.Perm.String))
		}
	}
	return out, nil
}

// RoleByID returns one role with its permissions, or nil.
func (r *Repository) RoleByID(ctx context.Context, id string) (*Role, error) {
	roles, err := r.Roles(ctx)
	if err != nil {
		return nil, err
	}
	for i := range roles {
		if roles[i].ID == id || roles[i].Key == id {
			return &roles[i], nil
		}
	}
	return nil, nil
}

// errLastSuperAdmin: the change would leave no active Super admin.
var errLastSuperAdmin = apperr.New("LAST_SUPER_ADMIN", "This is the last active Super admin. Make someone else Super admin first.")

// lockSuperAdmins locks the active Super admin rows for this transaction and counts them, so two
// changes at once can't both remove "the other" Super admin.
func lockSuperAdmins(tx *gorm.DB) (int, error) {
	var ids []string
	err := tx.Raw(`
		SELECT s.id FROM staff s JOIN staff_roles r ON r.id = s.role_id
		WHERE r.key = ? AND s.status = 'active' FOR UPDATE OF s`, access.RoleSuperAdmin).Scan(&ids).Error
	return len(ids), err
}

// changeMember applies one change to a staff member in a transaction, refusing it when it would
// leave no active Super admin. removesSuper says whether the change takes this member out of the
// active Super admins (disable, or a role change away from Super admin).
func (r *Repository) changeMember(ctx context.Context, m *Member, removesSuper bool, change func(tx *gorm.DB) error) error {
	return r.pg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if removesSuper && m.RoleKey == access.RoleSuperAdmin && m.Status == "active" {
			n, err := lockSuperAdmins(tx)
			if err != nil {
				return err
			}
			if n <= 1 {
				return errLastSuperAdmin
			}
		}
		return change(tx)
	})
}

// SetRole moves a staff member to another role.
func (r *Repository) SetRole(ctx context.Context, m *Member, role *Role) error {
	return r.changeMember(ctx, m, role.Key != access.RoleSuperAdmin, func(tx *gorm.DB) error {
		return tx.Exec(`UPDATE staff SET role_id = ? WHERE id = ?`, role.ID, m.ID).Error
	})
}

// SetStatus disables or re-enables a staff member. Disabling also ends every session.
func (r *Repository) SetStatus(ctx context.Context, m *Member, status string) error {
	return r.changeMember(ctx, m, status != "active", func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE staff SET status = ? WHERE id = ?`, status, m.ID).Error; err != nil {
			return err
		}
		if status != "active" {
			return tx.Exec(`UPDATE staff_sessions SET revoked_at = now() WHERE staff_id = ? AND revoked_at IS NULL`, m.ID).Error
		}
		return nil
	})
}

// errNotDisabled: only a disabled staff member can be removed from the team.
var errNotDisabled = apperr.New("STAFF_NOT_DISABLED", "Disable this staff member first, then remove them from the team.")

// Remove takes a disabled staff member off the team: status "removed", no email (so it can be
// used again), every session ended. The row stays so the audit log keeps naming them.
func (r *Repository) Remove(ctx context.Context, id, byStaffID string) error {
	return r.pg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Exec(`
			UPDATE staff SET status = 'removed', email = NULL, removed_at = now(), removed_by = NULLIF(?, '')::uuid
			WHERE id = ? AND status = 'disabled'`, byStaffID, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errNotDisabled
		}
		return tx.Exec(`UPDATE staff_sessions SET revoked_at = now() WHERE staff_id = ? AND revoked_at IS NULL`, id).Error
	})
}

// SetName changes the name the admin area shows for a staff member.
func (r *Repository) SetName(ctx context.Context, id, name string) error {
	return r.pg.DB.WithContext(ctx).Exec(`UPDATE staff SET name = ? WHERE id = ?`, name, id).Error
}

// SetEmail changes a staff member's email (lower case; "" clears it).
func (r *Repository) SetEmail(ctx context.Context, id, email string) error {
	return r.pg.DB.WithContext(ctx).Exec(`UPDATE staff SET email = NULLIF(?, '') WHERE id = ?`, email, id).Error
}

// SuperAdminEmails lists the email of every active Super admin who has one.
func (r *Repository) SuperAdminEmails(ctx context.Context) ([]Member, error) {
	rows := []Member{}
	err := r.pg.DB.WithContext(ctx).Raw(memberSelect+` WHERE r.key = ? AND s.status = 'active' AND COALESCE(s.email, '') <> ''`,
		access.RoleSuperAdmin).Scan(&rows).Error
	return rows, err
}

// ─── The "login required" switch ─────────────────────────────────────────────

// LoginRequired reads the switch. A missing row counts as off.
func (r *Repository) LoginRequired(ctx context.Context) (bool, error) {
	var on []bool
	err := r.pg.DB.WithContext(ctx).Raw(`SELECT login_required FROM staff_settings WHERE id`).Scan(&on).Error
	return len(on) == 1 && on[0], err
}

// SetLoginRequired turns the switch on or off.
func (r *Repository) SetLoginRequired(ctx context.Context, on bool, staffID string) error {
	return r.pg.DB.WithContext(ctx).Exec(`
		INSERT INTO staff_settings (id, login_required, updated_by, updated_at) VALUES (true, ?, NULLIF(?, '')::uuid, now())
		ON CONFLICT (id) DO UPDATE SET login_required = EXCLUDED.login_required, updated_by = EXCLUDED.updated_by, updated_at = now()`,
		on, staffID).Error
}

// NotReady lists active staff who would be locked out if the switch went on: no email, or never
// signed in with the staff sign-in.
func (r *Repository) NotReady(ctx context.Context) ([]Member, error) {
	rows := []Member{}
	err := r.pg.DB.WithContext(ctx).Raw(memberSelect + `
		WHERE s.status = 'active' AND (COALESCE(s.email, '') = '' OR s.last_login_at IS NULL) ORDER BY lower(s.name)`).Scan(&rows).Error
	return rows, err
}

// ─── Invites ─────────────────────────────────────────────────────────────────

// Invite is an open, accepted, revoked or expired invite.
type Invite struct {
	ID         string     `json:"id"`
	Email      string     `json:"email"`
	Name       string     `json:"name"`
	RoleID     string     `json:"role_id"`
	RoleKey    string     `json:"role_key"`
	RoleName   string     `json:"role_name"`
	ExpiresAt  time.Time  `json:"expires_at"`
	AcceptedAt *time.Time `json:"accepted_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	InvitedBy  string     `json:"invited_by,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	Expired    bool       `json:"expired"`
}

const inviteSelect = `
	SELECT i.id, i.email, i.name, i.role_id, r.key AS role_key, r.name AS role_name, i.expires_at, i.accepted_at,
		i.revoked_at, COALESCE(i.invited_by::text, '') AS invited_by, i.created_at, i.expires_at <= now() AS expired
	FROM staff_invites i JOIN staff_roles r ON r.id = i.role_id`

// errInviteOpen: this email already has an invite waiting.
var errInviteOpen = apperr.New("INVITE_EXISTS", "This email already has an invite waiting. Send it again instead.")

// CreateInvite stores a new invite and returns its id.
func (r *Repository) CreateInvite(ctx context.Context, email, name, roleID, tokenHash, invitedBy string, expires time.Time) (string, error) {
	var id string
	err := r.pg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// An open invite that already expired is closed first, so a fresh one can be sent
		if err := tx.Exec(`UPDATE staff_invites SET revoked_at = now()
			WHERE email = ? AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at <= now()`, email).Error; err != nil {
			return err
		}
		err := tx.Raw(`
			INSERT INTO staff_invites (email, name, role_id, token_hash, expires_at, invited_by)
			VALUES (?, ?, ?, ?, ?, NULLIF(?, '')::uuid) RETURNING id`, email, name, roleID, tokenHash, expires, invitedBy).Scan(&id).Error
		if err != nil && strings.Contains(err.Error(), "staff_invites_open_email_idx") {
			return errInviteOpen
		}
		return err
	})
	return id, err
}

// OpenInvites lists invites not yet accepted or revoked (expired ones included, marked).
func (r *Repository) OpenInvites(ctx context.Context) ([]Invite, error) {
	rows := []Invite{}
	err := r.pg.DB.WithContext(ctx).Raw(inviteSelect + `
		WHERE i.accepted_at IS NULL AND i.revoked_at IS NULL ORDER BY i.created_at DESC`).Scan(&rows).Error
	return rows, err
}

// InviteByID returns one invite, or nil.
func (r *Repository) InviteByID(ctx context.Context, id string) (*Invite, error) {
	return r.inviteWhere(ctx, `i.id::text = ?`, id)
}

// InviteByToken returns the invite whose link token hashes to tokenHash, or nil.
func (r *Repository) InviteByToken(ctx context.Context, tokenHash string) (*Invite, error) {
	return r.inviteWhere(ctx, `i.token_hash = ?`, tokenHash)
}

func (r *Repository) inviteWhere(ctx context.Context, cond string, arg any) (*Invite, error) {
	var rows []Invite
	if err := r.pg.DB.WithContext(ctx).Raw(inviteSelect+` WHERE `+cond, arg).Scan(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// RenewInvite gives an open invite a new link and 48 h again; the old link stops working.
func (r *Repository) RenewInvite(ctx context.Context, id, tokenHash string, expires time.Time) (bool, error) {
	res := r.pg.DB.WithContext(ctx).Exec(`
		UPDATE staff_invites SET token_hash = ?, expires_at = ?
		WHERE id::text = ? AND accepted_at IS NULL AND revoked_at IS NULL`, tokenHash, expires, id)
	return res.RowsAffected == 1, res.Error
}

// RevokeInvite cancels an open invite.
func (r *Repository) RevokeInvite(ctx context.Context, id string) (bool, error) {
	res := r.pg.DB.WithContext(ctx).Exec(`
		UPDATE staff_invites SET revoked_at = now() WHERE id::text = ? AND accepted_at IS NULL AND revoked_at IS NULL`, id)
	return res.RowsAffected == 1, res.Error
}

// errInviteUsed: the invite was used, cancelled or ran out while the person was joining.
var errInviteUsed = apperr.New("INVITE_INVALID", "This invite link has expired or was already used. Ask for a new one.")

// errAlreadyStaff: this account or email is already on the team.
var errAlreadyStaff = apperr.New("ALREADY_STAFF", "This mobile number or email is already on the admin team.")

// acceptInvite uses up the invite and adds the staff member, in one transaction, together with
// finishing the join challenge. The invite must still be open and unexpired; the account and email
// must not be on the team yet. It returns the new staff id.
func (r *Repository) acceptInvite(ctx context.Context, challengeID, inviteID, userID, name, mobile string) (string, error) {
	var staffID string
	err := r.pg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ok, err := finishChallenge(tx, challengeID, "email")
		if err != nil {
			return err
		}
		if !ok {
			return errCodeExpired
		}
		var inv []struct {
			ID, Email, Name, RoleID string
			InvitedBy               sql.NullString
		}
		if err := tx.Raw(`
			UPDATE staff_invites SET accepted_at = now()
			WHERE id = ? AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now()
			RETURNING id, email, name, role_id, invited_by::text AS invited_by`, inviteID).Scan(&inv).Error; err != nil {
			return err
		}
		if len(inv) == 0 {
			return errInviteUsed
		}
		// Someone removed from the team earlier comes back on their old row (so the audit trail
		// stays one person); anyone else on the team already, or the email in use, is refused
		var removedID string
		if err := tx.Raw(`SELECT id FROM staff WHERE user_id = ? AND status = 'removed'`, userID).Scan(&removedID).Error; err != nil {
			return err
		}
		var taken int64
		if err := tx.Raw(`SELECT count(*) FROM staff WHERE (user_id = ? AND status <> 'removed') OR lower(email) = ?`, userID, inv[0].Email).Scan(&taken).Error; err != nil {
			return err
		}
		if taken > 0 {
			return errAlreadyStaff
		}
		if name == "" {
			name = inv[0].Name
		}
		if removedID != "" {
			if err := tx.Raw(`
				UPDATE staff SET name = ?, email = ?, mobile = ?, status = 'active', role_id = ?, invited_by = ?::uuid,
					removed_at = NULL, removed_by = NULL
				WHERE id = ? RETURNING id`,
				name, inv[0].Email, mobile, inv[0].RoleID, nullString(inv[0].InvitedBy), removedID).Scan(&staffID).Error; err != nil {
				return err
			}
		} else if err := tx.Raw(`
			INSERT INTO staff (user_id, name, email, mobile, status, role_id, invited_by)
			VALUES (?, ?, ?, ?, 'active', ?, ?::uuid) RETURNING id`,
			userID, name, inv[0].Email, mobile, inv[0].RoleID, nullString(inv[0].InvitedBy)).Scan(&staffID).Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE staff_invites SET accepted_staff_id = ? WHERE id = ?`, staffID, inviteID).Error
	})
	return staffID, err
}

func nullString(s sql.NullString) any {
	if !s.Valid || s.String == "" {
		return nil
	}
	return s.String
}
