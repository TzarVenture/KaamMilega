// Package staff holds the admin team: who is staff, their role's permissions, and the audit log
// (admin platform plan, phase A01). The checks themselves live in internal/access.
package staff

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"km-backend/internal/access"
	"km-backend/internal/database"
)

// Repository is the Postgres store for staff, roles and the audit log.
type Repository struct {
	pg *database.PostgresDB
}

func NewRepository(pg *database.PostgresDB) *Repository { return &Repository{pg: pg} }

// Admin is a user with the "admin" role, as found in Mongo.
type Admin struct {
	UserID string
	Name   string
	Email  string
	Mobile string
}

// EnsureAdmin gives an admin a staff row with the Super admin role, unless they already have one
// (then their role is kept). An email another staff row already uses is left out rather than
// failing.
func (r *Repository) EnsureAdmin(ctx context.Context, a Admin) error {
	email := strings.ToLower(strings.TrimSpace(a.Email))
	return r.pg.DB.WithContext(ctx).Exec(`
		INSERT INTO staff (user_id, name, email, mobile, status, role_id)
		SELECT ?, ?, CASE WHEN ? = '' OR EXISTS (SELECT 1 FROM staff WHERE email = ?) THEN NULL ELSE ? END, ?, 'active', id
		FROM staff_roles WHERE key = ?
		ON CONFLICT DO NOTHING`,
		a.UserID, a.Name, email, email, email, a.Mobile, access.RoleSuperAdmin).Error
}

// Grant loads what a user may do. It is only called for users holding the "admin" role (the old
// gate still runs first): an admin with no staff row yet is made Super admin on the spot, so no
// existing admin is ever locked out. A disabled or invited staff member gets ErrNotStaff.
func (r *Repository) Grant(ctx context.Context, userID string) (access.Grant, error) {
	g, status, err := r.load(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		if err := r.EnsureAdmin(ctx, Admin{UserID: userID}); err != nil {
			return access.Grant{}, err
		}
		g, status, err = r.load(ctx, userID)
	}
	if err != nil {
		return access.Grant{}, err
	}
	if status != "active" {
		return access.Grant{}, access.ErrNotStaff
	}
	return g, nil
}

func (r *Repository) load(ctx context.Context, userID string) (access.Grant, string, error) {
	var rows []struct {
		StaffID string
		Status  string
		RoleKey string
		Perm    sql.NullString
	}
	err := r.pg.DB.WithContext(ctx).Raw(`
		SELECT s.id AS staff_id, s.status, r.key AS role_key, rp.permission_key AS perm
		FROM staff s
		JOIN staff_roles r ON r.id = s.role_id
		LEFT JOIN staff_role_permissions rp ON rp.role_id = r.id
		WHERE s.user_id = ?`, userID).Scan(&rows).Error
	if err != nil {
		return access.Grant{}, "", err
	}
	if len(rows) == 0 {
		return access.Grant{}, "", sql.ErrNoRows
	}
	g := access.Grant{StaffID: rows[0].StaffID, RoleKey: rows[0].RoleKey}
	for _, row := range rows {
		if row.Perm.Valid {
			g.Perms = append(g.Perms, access.Permission(row.Perm.String))
		}
	}
	return g, rows[0].Status, nil
}

// WriteAudit appends one audit row.
func (r *Repository) WriteAudit(ctx context.Context, e access.Entry) error {
	at := e.At
	if at.IsZero() {
		at = time.Now()
	}
	return r.pg.DB.WithContext(ctx).Exec(`
		INSERT INTO audit_log (at, staff_id, user_id, role_key, action, permission, method, path,
			target_type, target_id, before, after, reason, ip, user_agent)
		VALUES (?, NULLIF(?, '')::uuid, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?::jsonb, ?, ?, ?)`,
		at, e.StaffID, e.UserID, e.RoleKey, e.Action, string(e.Permission), e.Method, e.Path,
		e.TargetType, e.TargetID, jsonOrNil(e.Before), jsonOrNil(e.After), e.Reason, e.IP, e.UserAgent).Error
}

func jsonOrNil(b json.RawMessage) any {
	if len(b) == 0 {
		return nil
	}
	return string(b)
}

// AuditFilter narrows the audit log list. Zero values mean "any".
type AuditFilter struct {
	Limit      int
	BeforeID   int64 // the page after this id (ids only grow, so newest first)
	StaffID    string
	UserID     string
	Action     string
	TargetType string
	TargetID   string
	From, To   time.Time // only rows at or after From and before To (zero = no limit)
}

// ListAudit returns audit rows newest first.
func (r *Repository) ListAudit(ctx context.Context, f AuditFilter) ([]access.Entry, error) {
	if f.Limit <= 0 {
		f.Limit = 50
	}
	if f.Limit > 5000 {
		f.Limit = 5000
	}
	q := `SELECT id, at, COALESCE(staff_id::text, '') AS staff_id, COALESCE(user_id, '') AS user_id, role_key, action,
			permission, method, path, target_type, target_id, before::text AS before, after::text AS after, reason, ip, user_agent
		FROM audit_log WHERE true`
	var args []any
	add := func(cond string, v any) { q += " AND " + cond; args = append(args, v) }
	if f.BeforeID > 0 {
		add("id < ?", f.BeforeID)
	}
	if f.StaffID != "" {
		add("staff_id::text = ?", f.StaffID)
	}
	if f.UserID != "" {
		add("user_id = ?", f.UserID)
	}
	if f.Action != "" {
		add("action = ?", f.Action)
	}
	if f.TargetType != "" {
		add("target_type = ?", f.TargetType)
	}
	if f.TargetID != "" {
		add("target_id = ?", f.TargetID)
	}
	if !f.From.IsZero() {
		add("at >= ?", f.From)
	}
	if !f.To.IsZero() {
		add("at < ?", f.To)
	}
	q += " ORDER BY id DESC LIMIT ?"
	args = append(args, f.Limit)

	var rows []struct {
		ID                               int64
		At                               time.Time
		StaffID, UserID, RoleKey, Action string
		Permission, Method, Path         string
		TargetType, TargetID             string
		Before, After                    sql.NullString
		Reason, IP, UserAgent            string
	}
	if err := r.pg.DB.WithContext(ctx).Raw(q, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]access.Entry, len(rows))
	for i, row := range rows {
		out[i] = access.Entry{ID: row.ID, At: row.At, StaffID: row.StaffID, UserID: row.UserID, RoleKey: row.RoleKey,
			Action: row.Action, Permission: access.Permission(row.Permission), Method: row.Method, Path: row.Path,
			TargetType: row.TargetType, TargetID: row.TargetID, Reason: row.Reason, IP: row.IP, UserAgent: row.UserAgent}
		if row.Before.Valid {
			out[i].Before = json.RawMessage(row.Before.String)
		}
		if row.After.Valid {
			out[i].After = json.RawMessage(row.After.String)
		}
	}
	return out, nil
}

// PurgeAudit removes audit rows older than one year and says how many went.
func (r *Repository) PurgeAudit(ctx context.Context) (int64, error) {
	var n int64
	err := r.pg.DB.WithContext(ctx).Raw(`SELECT purge_audit_log()`).Scan(&n).Error
	return n, err
}
