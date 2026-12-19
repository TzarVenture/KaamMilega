package access

import (
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

type fakeWorld struct {
	grants     map[string]Grant // by user id
	entries    []Entry
	failAudit  bool
	resolveErr error
}

func newWorld(t *testing.T) *fakeWorld {
	w := &fakeWorld{grants: map[string]Grant{}}
	SetResolver(func(_ context.Context, userID string) (Grant, error) {
		if w.resolveErr != nil {
			return Grant{}, w.resolveErr
		}
		g, ok := w.grants[userID]
		if !ok {
			return Grant{}, ErrNotStaff
		}
		return g, nil
	})
	SetAuditWriter(func(_ context.Context, e Entry) error {
		if w.failAudit {
			return errors.New("audit store down")
		}
		w.entries = append(w.entries, e)
		return nil
	})
	t.Cleanup(func() { SetResolver(nil); SetAuditWriter(nil) })
	return w
}

// fakeAuth signs a request in as user "u1". With "admin" in the X-Roles header it stands for
// StaffAuth (a live staff session); otherwise for the member sign-in, which never brings one.
func fakeAuth(c *fiber.Ctx) error {
	c.Locals("user_id", "u1")
	if r := c.Get("X-Roles"); r != "" {
		c.Locals("roles", strings.Split(r, ","))
		if slices.Contains(strings.Split(r, ","), "admin") {
			c.Locals(localStaff, &StaffSession{ID: "sess1", StaffID: "s1", UserID: "u1"})
		}
	}
	return c.Next()
}

func testApp(perm Permission, handler fiber.Handler) *fiber.App {
	app := fiber.New()
	auth := fakeAuth
	app.Get("/api/admin/things/:id", auth, RequirePermission(perm), handler)
	app.Post("/api/admin/things/:id", auth, RequirePermission(perm), handler)
	return app
}

func ok(c *fiber.Ctx) error { return c.SendString("done") }

func call(t *testing.T, app *fiber.App, method, roles string) int {
	t.Helper()
	req := httptest.NewRequest(method, "/api/admin/things/abc", nil)
	if roles != "" {
		req.Header.Set("X-Roles", roles)
	}
	res, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode
}

func TestUserWithoutAdminRoleIsDenied(t *testing.T) {
	w := newWorld(t)
	w.grants["u1"] = Grant{StaffID: "s1", RoleKey: RoleSuperAdmin}
	if got := call(t, testApp(UsersView, ok), "GET", "user"); got != 401 {
		t.Fatalf("status %d, want 401", got)
	}
}

func TestRoleWithPermissionIsAllowed(t *testing.T) {
	w := newWorld(t)
	w.grants["u1"] = Grant{StaffID: "s1", RoleKey: RoleSupportAgent, Perms: []Permission{UsersView}}
	if got := call(t, testApp(UsersView, ok), "GET", "admin"); got != 200 {
		t.Fatalf("status %d, want 200", got)
	}
}

func TestRoleWithoutPermissionIsDeniedAndLogged(t *testing.T) {
	w := newWorld(t)
	w.grants["u1"] = Grant{StaffID: "s1", RoleKey: RoleSupportAgent, Perms: []Permission{UsersView}}
	ran := false
	app := testApp(PayoutsManage, func(c *fiber.Ctx) error { ran = true; return ok(c) })
	if got := call(t, app, "POST", "admin"); got != 403 {
		t.Fatalf("status %d, want 403", got)
	}
	if ran {
		t.Fatal("handler ran for a denied request")
	}
	if len(w.entries) != 1 || w.entries[0].Action != ActionDenied || w.entries[0].Permission != PayoutsManage {
		t.Fatalf("entries = %+v, want one access.denied for payouts.manage", w.entries)
	}
}

func TestSuperAdminHasEveryPermission(t *testing.T) {
	w := newWorld(t)
	w.grants["u1"] = Grant{StaffID: "s1", RoleKey: RoleSuperAdmin} // no rows needed
	for _, p := range All {
		if got := call(t, testApp(p, ok), "GET", "admin"); got != 200 {
			t.Fatalf("%s: status %d, want 200", p, got)
		}
	}
}

func TestAdminWithNoStaffAccessIsDenied(t *testing.T) {
	newWorld(t) // no grant for u1 (for example a disabled staff member)
	if got := call(t, testApp(UsersView, ok), "GET", "admin"); got != 403 {
		t.Fatalf("status %d, want 403", got)
	}
}

func TestResolverFailureFailsClosed(t *testing.T) {
	w := newWorld(t)
	w.resolveErr = errors.New("db down")
	if got := call(t, testApp(UsersView, ok), "GET", "admin"); got < 500 {
		t.Fatalf("status %d, want a 5xx", got)
	}
}

func TestNoResolverFailsClosed(t *testing.T) {
	newWorld(t)
	SetResolver(nil)
	if got := call(t, testApp(UsersView, ok), "GET", "admin"); got == 200 {
		t.Fatal("allowed with no resolver installed")
	}
}

func TestSuccessfulWriteIsAudited(t *testing.T) {
	w := newWorld(t)
	w.grants["u1"] = Grant{StaffID: "s1", RoleKey: RoleSuperAdmin}
	if got := call(t, testApp(ContentManage, ok), "POST", "admin"); got != 200 {
		t.Fatalf("status %d", got)
	}
	if len(w.entries) != 1 {
		t.Fatalf("entries = %+v, want 1", w.entries)
	}
	e := w.entries[0]
	if e.Action != "POST /api/admin/things/:id" || e.TargetID != "abc" || e.TargetType != "things" ||
		e.StaffID != "s1" || e.UserID != "u1" || e.RoleKey != RoleSuperAdmin || e.Permission != ContentManage {
		t.Fatalf("entry = %+v", e)
	}
}

func TestReadsAreNotAudited(t *testing.T) {
	w := newWorld(t)
	w.grants["u1"] = Grant{StaffID: "s1", RoleKey: RoleSuperAdmin}
	call(t, testApp(UsersView, ok), "GET", "admin")
	if len(w.entries) != 0 {
		t.Fatalf("entries = %+v, want none", w.entries)
	}
}

func TestFailedWriteIsNotAudited(t *testing.T) {
	w := newWorld(t)
	w.grants["u1"] = Grant{StaffID: "s1", RoleKey: RoleSuperAdmin}
	bad := func(c *fiber.Ctx) error { return c.Status(400).SendString("no") }
	broken := func(c *fiber.Ctx) error { return errors.New("boom") }
	call(t, testApp(ContentManage, bad), "POST", "admin")
	call(t, testApp(ContentManage, broken), "POST", "admin")
	if len(w.entries) != 0 {
		t.Fatalf("entries = %+v, want none", w.entries)
	}
}

func TestAuditFailureNeverBreaksTheAction(t *testing.T) {
	w := newWorld(t)
	w.grants["u1"] = Grant{StaffID: "s1", RoleKey: RoleSuperAdmin}
	w.failAudit = true
	if got := call(t, testApp(ContentManage, ok), "POST", "admin"); got != 200 {
		t.Fatalf("status %d, want 200", got)
	}
}

func TestExplicitRecordReplacesTheAutomaticEntry(t *testing.T) {
	w := newWorld(t)
	w.grants["u1"] = Grant{StaffID: "s1", RoleKey: RoleSuperAdmin}
	h := func(c *fiber.Ctx) error {
		Record(c, "user.roles_change", "user", "abc", []string{"user"}, []string{"user", "expert"}, "")
		return ok(c)
	}
	call(t, testApp(RolesManage, h), "POST", "admin")
	if len(w.entries) != 1 || w.entries[0].Action != "user.roles_change" || w.entries[0].StaffID != "s1" {
		t.Fatalf("entries = %+v, want only the explicit one", w.entries)
	}
	if string(w.entries[0].Before) != `["user"]` || string(w.entries[0].After) != `["user","expert"]` {
		t.Fatalf("before/after = %s / %s", w.entries[0].Before, w.entries[0].After)
	}
}

func TestAllowsChecksTheStaffPermission(t *testing.T) {
	w := newWorld(t)
	w.grants["u1"] = Grant{StaffID: "s1", RoleKey: RoleSupportAgent, Perms: []Permission{UsersView}}
	got := map[string]bool{}
	app := fiber.New()
	app.Get("/x", fakeAuth, func(c *fiber.Ctx) error {
		got[c.Get("X-Roles")+" view"] = Allows(c, UsersView)
		got[c.Get("X-Roles")+" moderate"] = Allows(c, ReportsModerate)
		return nil
	})
	for _, roles := range []string{"admin", "user"} {
		req := httptest.NewRequest("GET", "/x", nil)
		req.Header.Set("X-Roles", roles)
		if _, err := app.Test(req, -1); err != nil {
			t.Fatal(err)
		}
	}
	if !got["admin view"] || got["admin moderate"] || got["user view"] {
		t.Fatalf("got %v", got)
	}
}

func TestTruncateNeverSplitsACharacter(t *testing.T) {
	got := truncate("abé", 3) // é is two bytes; byte 3 falls inside it
	if got != "ab" {
		t.Fatalf("truncate = %q, want %q", got, "ab")
	}
}
