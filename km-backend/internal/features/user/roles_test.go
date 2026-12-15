package user

import (
	"km-backend/internal/access"
	"slices"
	"testing"
)

func TestRoleChangeCannotGrantAdmin(t *testing.T) {
	if _, err := nextRoles([]string{"user"}, []string{"user", "admin"}); err == nil {
		t.Fatal("granting admin was accepted")
	}
}

func TestRoleChangeRejectsUnknownRoles(t *testing.T) {
	if _, err := nextRoles([]string{"user"}, []string{"superadmin"}); err == nil {
		t.Fatal("an unknown role was accepted")
	}
}

func TestRoleChangeCannotRemoveAdmin(t *testing.T) {
	if _, err := nextRoles([]string{"user", "admin"}, []string{"user", "expert"}); err == nil {
		t.Fatal("removing admin was accepted")
	}
}

func TestRoleChangeKeepsAnUnchangedAdmin(t *testing.T) {
	got, err := nextRoles([]string{"user", "admin"}, []string{"user", "admin", "expert"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"user", "admin", "expert"}) {
		t.Fatalf("roles = %v", got)
	}
}

func TestRoleChangeSetsPlainRoles(t *testing.T) {
	got, err := nextRoles([]string{"user", "expert"}, []string{"user", "recruiter", "recruiter"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"user", "recruiter"}) {
		t.Fatalf("roles = %v, want [user recruiter]", got)
	}
}

func TestAdminProfileEditCannotChangeRoles(t *testing.T) {
	got := adminProfileUpdates(map[string]interface{}{"name": "Asha", "roles": []interface{}{"admin"}})
	if _, has := got["roles"]; has || got["name"] != "Asha" {
		t.Fatalf("updates = %v, want name only", got)
	}
}

func TestOnlyRoleManagersEditAnAdminsProfile(t *testing.T) {
	support := access.Grant{RoleKey: access.RoleSupportAgent, Perms: []access.Permission{access.UsersEdit}}
	super := access.Grant{RoleKey: access.RoleSuperAdmin}
	if canEditProfile([]string{"user", "admin"}, support) {
		t.Fatal("support could edit an admin's profile")
	}
	if !canEditProfile([]string{"user", "admin"}, super) {
		t.Fatal("super admin could not edit an admin's profile")
	}
	if !canEditProfile([]string{"user"}, support) {
		t.Fatal("support could not edit a normal user's profile")
	}
}
