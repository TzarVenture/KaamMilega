package staff

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"km-backend/internal/access"

	"gorm.io/gorm"
)

// Roles grid storage (phase A03): role details with how many people use them, the permission
// list with its labels, and creating, changing and deleting roles.

// PermissionInfo is one permission as the roles grid shows it.
type PermissionInfo struct {
	Key   string `json:"key"`
	Group string `json:"group"`
	Label string `json:"label"`
}

// RoleDetail is a role with its permissions and how many staff and open invites use it.
type RoleDetail struct {
	Role
	IsSystem    bool      `json:"is_system"`
	Members     int       `json:"members"`
	OpenInvites int       `json:"open_invites"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PermissionList returns every permission in the order of access.All (grouped as the code lists
// them), with the group and label stored in the database.
func (r *Repository) PermissionList(ctx context.Context) ([]PermissionInfo, error) {
	var rows []struct{ Key, GroupName, Label string }
	if err := r.pg.DB.WithContext(ctx).Raw(`SELECT key, group_name, label FROM staff_permissions`).Scan(&rows).Error; err != nil {
		return nil, err
	}
	byKey := map[string]PermissionInfo{}
	for _, row := range rows {
		byKey[row.Key] = PermissionInfo{Key: row.Key, Group: row.GroupName, Label: row.Label}
	}
	out := make([]PermissionInfo, 0, len(access.All))
	for _, p := range access.All {
		if info, ok := byKey[string(p)]; ok {
			out = append(out, info)
		}
	}
	return out, nil
}

// RoleDetails returns every role with its permissions and usage, in the order they were made.
func (r *Repository) RoleDetails(ctx context.Context) ([]RoleDetail, error) {
	roles, err := r.Roles(ctx)
	if err != nil {
		return nil, err
	}
	var usage []struct {
		ID          string
		IsSystem    bool
		Members     int
		OpenInvites int
		UpdatedAt   time.Time
	}
	err = r.pg.DB.WithContext(ctx).Raw(`
		SELECT r.id, r.is_system, r.updated_at,
			(SELECT count(*) FROM staff s WHERE s.role_id = r.id) AS members,
			(SELECT count(*) FROM staff_invites i WHERE i.role_id = r.id AND i.accepted_at IS NULL AND i.revoked_at IS NULL) AS open_invites
		FROM staff_roles r`).Scan(&usage).Error
	if err != nil {
		return nil, err
	}
	out := make([]RoleDetail, len(roles))
	for i, role := range roles {
		out[i] = RoleDetail{Role: role}
		for _, u := range usage {
			if u.ID == role.ID {
				out[i].IsSystem, out[i].Members, out[i].OpenInvites, out[i].UpdatedAt = u.IsSystem, u.Members, u.OpenInvites, u.UpdatedAt
			}
		}
	}
	return out, nil
}

// RoleDetailByID returns one role with its usage, or nil.
func (r *Repository) RoleDetailByID(ctx context.Context, id string) (*RoleDetail, error) {
	all, err := r.RoleDetails(ctx)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == id {
			return &all[i], nil
		}
	}
	return nil, nil
}

var keyChars = regexp.MustCompile(`[^a-z0-9]+`)

// roleKeyFrom turns a role name into a key that fits the staff_roles CHECK (^[a-z][a-z0-9_]{1,40}$).
// A name with no Latin letters or digits (for example in Hindi) gets a random key.
func roleKeyFrom(name string) string {
	k := strings.Trim(keyChars.ReplaceAllString(strings.ToLower(name), "_"), "_")
	if len(k) > 30 {
		k = strings.TrimRight(k[:30], "_")
	}
	if k == "" {
		b := make([]byte, 4)
		_, _ = rand.Read(b)
		return "role_" + hex.EncodeToString(b)
	}
	if k[0] < 'a' || k[0] > 'z' {
		k = "role_" + k
	}
	if len(k) < 2 {
		k += "_role"
	}
	return k
}

// CreateRole adds a custom role with these permissions and returns its id. The key comes from
// the name; a taken key gets a number on the end.
func (r *Repository) CreateRole(ctx context.Context, name, description string, perms []access.Permission, createdBy string) (string, error) {
	base := roleKeyFrom(name)
	var id string
	err := r.pg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		key := base
		for n := 2; ; n++ {
			var taken int64
			if err := tx.Raw(`SELECT count(*) FROM staff_roles WHERE key = ?`, key).Scan(&taken).Error; err != nil {
				return err
			}
			if taken == 0 {
				break
			}
			key = base + "_" + strconv.Itoa(n)
		}
		if err := tx.Raw(`
			INSERT INTO staff_roles (key, name, description, is_system, created_by)
			VALUES (?, ?, ?, false, (SELECT user_id FROM staff WHERE id::text = ?)) RETURNING id`,
			key, name, description, createdBy).Scan(&id).Error; err != nil {
			return err
		}
		return setPerms(tx, id, perms)
	})
	return id, err
}

// UpdateRole changes a role's name, description and permissions in one transaction, with the role
// row locked so two edits at once can't mix.
func (r *Repository) UpdateRole(ctx context.Context, id, name, description string, perms []access.Permission) error {
	return r.pg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var locked []string
		if err := tx.Raw(`SELECT id FROM staff_roles WHERE id = ? FOR UPDATE`, id).Scan(&locked).Error; err != nil {
			return err
		}
		if len(locked) == 0 {
			return errNoRole
		}
		if err := tx.Exec(`UPDATE staff_roles SET name = ?, description = ?, updated_at = now() WHERE id = ?`, name, description, id).Error; err != nil {
			return err
		}
		return setPerms(tx, id, perms)
	})
}

func setPerms(tx *gorm.DB, roleID string, perms []access.Permission) error {
	if err := tx.Exec(`DELETE FROM staff_role_permissions WHERE role_id = ?`, roleID).Error; err != nil {
		return err
	}
	for _, p := range perms {
		if err := tx.Exec(`INSERT INTO staff_role_permissions (role_id, permission_key) VALUES (?, ?)`, roleID, string(p)).Error; err != nil {
			return err
		}
	}
	return nil
}

// DeleteRole removes a custom role nobody uses (no staff, disabled ones included, and no open
// invite: invites would otherwise be deleted with it). It reports false when the role is gone.
func (r *Repository) DeleteRole(ctx context.Context, id string) (bool, error) {
	var deleted bool
	err := r.pg.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []struct{ IsSystem bool }
		if err := tx.Raw(`SELECT is_system FROM staff_roles WHERE id = ? FOR UPDATE`, id).Scan(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		if rows[0].IsSystem {
			return errSystemRole
		}
		var used int64
		if err := tx.Raw(`
			SELECT (SELECT count(*) FROM staff WHERE role_id = ?) +
				(SELECT count(*) FROM staff_invites WHERE role_id = ? AND accepted_at IS NULL AND revoked_at IS NULL)`,
			id, id).Scan(&used).Error; err != nil {
			return err
		}
		if used > 0 {
			return errRoleInUse
		}
		res := tx.Exec(`DELETE FROM staff_roles WHERE id = ?`, id)
		deleted = res.RowsAffected > 0
		return res.Error
	})
	return deleted, err
}

// RoleNameTaken reports whether another role (not exceptID) already has this name, ignoring case.
func (r *Repository) RoleNameTaken(ctx context.Context, name, exceptID string) (bool, error) {
	var n int64
	err := r.pg.DB.WithContext(ctx).Raw(`SELECT count(*) FROM staff_roles WHERE lower(name) = lower(?) AND id::text <> ?`, name, exceptID).Scan(&n).Error
	return n > 0, err
}

// sortPerms orders permissions as access.All lists them and drops repeats.
func sortPerms(perms []access.Permission) []access.Permission {
	out := []access.Permission{}
	for _, p := range access.All {
		if slices.Contains(perms, p) {
			out = append(out, p)
		}
	}
	return out
}

// AuditActions lists the actions in the audit log, for the audit page's filter.
func (r *Repository) AuditActions(ctx context.Context) ([]string, error) {
	out := []string{}
	err := r.pg.DB.WithContext(ctx).Raw(`SELECT DISTINCT action FROM audit_log ORDER BY action LIMIT 500`).Scan(&out).Error
	return out, err
}
