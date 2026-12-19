package staff

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"km-backend/internal/access"
	"km-backend/internal/config"

	"github.com/gofiber/fiber/v2"
)

// staffSignIn stands in for a signed-in browser: it opens a real staff session for the account in
// the X-User header, puts its cookie on the request and runs the real StaffAuth.
func staffSignIn(h *harness) fiber.Handler {
	auth := access.StaffAuth()
	return func(c *fiber.Ctx) error {
		uid := c.Get("X-User")
		if m, err := h.repo.MemberByUserID(c.UserContext(), uid); err == nil && m != nil {
			sid, err := h.repo.CreateSession(c.UserContext(), m.ID, "", "", "", time.Now().Add(access.StaffSessionMax), false)
			if err != nil {
				return err
			}
			tok, err := access.IssueStaffToken(testSecret, uid, m.ID, sid, time.Now())
			if err != nil {
				return err
			}
			c.Request().Header.SetCookie(access.StaffCookie, tok)
		}
		return auth(c)
	}
}

// rolesApp mounts the roles, audit and home handlers behind the real staff sign-in and permission
// check, signed in as the X-User account.
func rolesApp(h *harness) (*fiber.App, *RolesApi) {
	cfg := &config.Config{JWTSecret: testSecret, FrontendURL: "https://example.test"}
	roles := &RolesApi{repo: h.repo, mailer: h.mail, cfg: cfg, goAsync: func(f func()) { f() }}
	audit := &Api{repo: h.repo, cfg: cfg}
	home := &HomeApi{repo: h.repo, cfg: cfg}
	app := fiber.New()
	user := staffSignIn(h)
	app.Get("/api/admin/roles", user, access.RequirePermission(access.RolesManage), roles.list)
	app.Post("/api/admin/roles", user, access.RequirePermission(access.RolesManage), roles.create)
	app.Put("/api/admin/roles/:id", user, access.RequirePermission(access.RolesManage), roles.update)
	app.Delete("/api/admin/roles/:id", user, access.RequirePermission(access.RolesManage), roles.remove)
	app.Get("/api/admin/audit-log", user, access.RequirePermission(access.AuditView), audit.list)
	app.Get("/api/admin/audit-log/export", user, access.RequirePermission(access.AuditView), audit.export)
	app.Get("/api/admin/home", user, access.RequirePermission(access.DashboardView), home.home)
	return app, roles
}

func do(t *testing.T, app *fiber.App, method, path, userID string, body any) (int, map[string]any, string) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User", userID)
	resp, err := app.Test(req, 10000)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out, string(raw)
}

func roleID(t *testing.T, h *harness, key string) string {
	t.Helper()
	r, err := h.repo.RoleByID(context.Background(), key)
	if err != nil || r == nil {
		t.Fatalf("role %s: %v", key, err)
	}
	return r.ID
}

func TestSuperAdminRoleCantBeChanged(t *testing.T) {
	h := newHarness(t)
	app, _ := rolesApp(h)
	super := h.member(t, access.RoleSuperAdmin, "9000000101", "s@example.test")
	id := roleID(t, h, access.RoleSuperAdmin)
	code, _, raw := do(t, app, http.MethodPut, "/api/admin/roles/"+id, super.UserID,
		map[string]any{"name": "Super admin", "permissions": []string{"dashboard.view"}})
	if code != 403 || !strings.Contains(raw, "ROLE_LOCKED_FORBIDDEN") {
		t.Fatalf("edited super admin role: %d %s", code, raw)
	}
	if code, _, raw := do(t, app, http.MethodDelete, "/api/admin/roles/"+id, super.UserID, nil); code != 403 {
		t.Fatalf("deleted super admin role: %d %s", code, raw)
	}
	r, _ := h.repo.RoleByID(context.Background(), access.RoleSuperAdmin)
	if len(r.Perms) != len(access.All) {
		t.Fatalf("super admin role lost permissions: %d", len(r.Perms))
	}
}

func TestRoleEditRules(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	app, _ := rolesApp(h)
	super := h.member(t, access.RoleSuperAdmin, "9000000102", "s@example.test")

	// A custom role that can manage roles but lacks bank.reveal
	code, out, raw := do(t, app, http.MethodPost, "/api/admin/roles", super.UserID, map[string]any{
		"name": "Role keeper", "description": "Looks after roles", "permissions": []string{"dashboard.view", "roles.manage", "users.view"}})
	if code != 200 {
		t.Fatalf("create: %d %s", code, raw)
	}
	keeperID := out["id"].(string)
	if out["key"] != "role_keeper" {
		t.Fatalf("key = %v", out["key"])
	}
	keeper := h.member(t, "role_keeper", "9000000103", "k@example.test")

	// Own role: refused
	if code, _, raw := do(t, app, http.MethodPut, "/api/admin/roles/"+keeperID, keeper.UserID,
		map[string]any{"name": "Role keeper", "permissions": []string{"dashboard.view", "roles.manage", "users.view", "bank.reveal"}}); code != 403 || !strings.Contains(raw, "ROLE_SELF_FORBIDDEN") {
		t.Fatalf("edited own role: %d %s", code, raw)
	}
	// A role with a permission they lack (finance has bank.reveal): refused
	if code, _, raw := do(t, app, http.MethodPut, "/api/admin/roles/"+roleID(t, h, access.RoleFinance), keeper.UserID,
		map[string]any{"name": "Finance", "permissions": []string{"dashboard.view"}}); code != 403 || !strings.Contains(raw, "STAFF_ABOVE_FORBIDDEN") {
		t.Fatalf("edited a role above them: %d %s", code, raw)
	}
	// Giving a permission they lack: refused, on create and update
	if code, _, raw := do(t, app, http.MethodPost, "/api/admin/roles", keeper.UserID,
		map[string]any{"name": "Sneaky", "permissions": []string{"bank.reveal"}}); code != 403 {
		t.Fatalf("created a role with a permission they lack: %d %s", code, raw)
	}
	code, out, raw = do(t, app, http.MethodPost, "/api/admin/roles", keeper.UserID,
		map[string]any{"name": "Viewer", "permissions": []string{"users.view"}})
	if code != 200 {
		t.Fatalf("create within own permissions: %d %s", code, raw)
	}
	viewerID := out["id"].(string)
	if code, _, raw := do(t, app, http.MethodPut, "/api/admin/roles/"+viewerID, keeper.UserID,
		map[string]any{"name": "Viewer", "permissions": []string{"users.view", "payouts.manage"}}); code != 403 {
		t.Fatalf("added a permission they lack: %d %s", code, raw)
	}
	// Unknown permission and bad name
	if code, _, raw := do(t, app, http.MethodPut, "/api/admin/roles/"+viewerID, super.UserID,
		map[string]any{"name": "Viewer", "permissions": []string{"nope.never"}}); code != 400 || !strings.Contains(raw, "PERMISSION_UNKNOWN") {
		t.Fatalf("unknown permission: %d %s", code, raw)
	}
	if code, _, _ := do(t, app, http.MethodPost, "/api/admin/roles", super.UserID, map[string]any{"name": "x"}); code != 400 {
		t.Fatalf("one-letter name: %d", code)
	}
	if code, _, raw := do(t, app, http.MethodPost, "/api/admin/roles", super.UserID, map[string]any{"name": "viewer"}); code != 400 || !strings.Contains(raw, "ROLE_NAME_TAKEN") {
		t.Fatalf("same name: %d %s", code, raw)
	}

	// Super admin changes the keeper's role: it applies at once here (cache cleared)
	viewer := h.member(t, "viewer", "9000000104", "v@example.test")
	if g, _ := h.repo.Grant(ctx, viewer.UserID); g.Has(access.PaymentsView) {
		t.Fatal("viewer starts with payments.view")
	}
	code, _, raw = do(t, app, http.MethodGet, "/api/admin/roles", keeper.UserID, nil)
	if code != 200 {
		t.Fatalf("list: %d %s", code, raw)
	}
	h.mail.notices = nil
	if code, _, raw := do(t, app, http.MethodPut, "/api/admin/roles/"+keeperID, super.UserID,
		map[string]any{"name": "Role keeper", "permissions": []string{"dashboard.view", "users.view"}}); code != 200 {
		t.Fatalf("super edits keeper: %d %s", code, raw)
	}
	// keeper no longer has roles.manage, on the very next request
	if code, _, _ := do(t, app, http.MethodGet, "/api/admin/roles", keeper.UserID, nil); code != 403 {
		t.Fatalf("keeper still manages roles: %d", code)
	}
	if len(h.mail.notices) != 1 || !strings.Contains(h.mail.notices[0].Subject, "Role keeper") {
		t.Fatalf("alerts = %+v", h.mail.notices)
	}
	rows, _ := h.repo.ListAudit(ctx, AuditFilter{Action: "role.update"})
	if len(rows) != 1 || !strings.Contains(string(rows[0].Before), "roles.manage") || strings.Contains(string(rows[0].After), "roles.manage") {
		t.Fatalf("audit = %+v", rows)
	}
}

func TestRoleInUseCantBeDeleted(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	app, _ := rolesApp(h)
	super := h.member(t, access.RoleSuperAdmin, "9000000105", "s@example.test")

	if code, _, raw := do(t, app, http.MethodDelete, "/api/admin/roles/"+roleID(t, h, access.RoleSupportAgent), super.UserID, nil); code != 403 || !strings.Contains(raw, "ROLE_SYSTEM_FORBIDDEN") {
		t.Fatalf("deleted a system role: %d %s", code, raw)
	}
	_, out, _ := do(t, app, http.MethodPost, "/api/admin/roles", super.UserID, map[string]any{"name": "Analyst", "permissions": []string{"dashboard.view"}})
	id := out["id"].(string)

	// An open invite counts as use (deleting would delete the invite with it)
	h.invite(t, "new@example.test", "analyst", time.Hour)
	if code, _, raw := do(t, app, http.MethodDelete, "/api/admin/roles/"+id, super.UserID, nil); code != 400 || !strings.Contains(raw, "ROLE_IN_USE") {
		t.Fatalf("deleted a role with an open invite: %d %s", code, raw)
	}
	h.pg.DB.Exec(`UPDATE staff_invites SET revoked_at = now()`)
	// So does a staff member, even a disabled one
	uid := addStaff(t, h.pg, "analyst", "disabled")
	if code, _, _ := do(t, app, http.MethodDelete, "/api/admin/roles/"+id, super.UserID, nil); code != 400 {
		t.Fatalf("deleted a role a staff member has: %d", code)
	}
	h.pg.DB.Exec(`DELETE FROM staff WHERE user_id = ?`, uid)
	if code, _, raw := do(t, app, http.MethodDelete, "/api/admin/roles/"+id, super.UserID, nil); code != 200 {
		t.Fatalf("delete unused: %d %s", code, raw)
	}
	if r, _ := h.repo.RoleByID(ctx, id); r != nil {
		t.Fatal("role still there")
	}
	rows, _ := h.repo.ListAudit(ctx, AuditFilter{Action: "role.delete"})
	if len(rows) != 1 {
		t.Fatalf("delete not audited: %+v", rows)
	}
}

func TestRoleKeyFromName(t *testing.T) {
	cases := map[string]string{"Read-only analyst": "read_only_analyst", "  Marketing  ": "marketing", "24x7 desk": "role_24x7_desk"}
	for name, want := range cases {
		if got := roleKeyFrom(name); got != want {
			t.Errorf("%q -> %q, want %q", name, got, want)
		}
	}
	if k := roleKeyFrom("सहायता टीम"); !strings.HasPrefix(k, "role_") || len(k) != 13 {
		t.Errorf("hindi name key = %q", k)
	}
}

func TestStaffRoleChangeEmailsSuperAdmins(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	super := h.member(t, access.RoleSuperAdmin, "9000000106", "s@example.test")
	agent := h.member(t, access.RoleSupportAgent, "9000000107", "a@example.test")
	m := &ManageApi{repo: h.repo, accounts: h.accounts, mailer: h.mail, cfg: &config.Config{FrontendURL: "https://example.test"}, goAsync: func(f func()) { f() }}
	app := fiber.New()
	app.Put("/api/admin/staff/:id/role", staffSignIn(h), access.RequirePermission(access.StaffManage), m.setRole)

	if code, _, raw := do(t, app, http.MethodPut, "/api/admin/staff/"+agent.ID+"/role", super.UserID,
		map[string]string{"role_id": roleID(t, h, access.RoleSuperAdmin)}); code != 200 {
		t.Fatalf("set role: %d %s", code, raw)
	}
	if len(h.mail.notices) != 2 { // both Super admins (the new one included) have an email
		t.Fatalf("notices = %d", len(h.mail.notices))
	}
	if !strings.HasPrefix(h.mail.notices[0].Subject, "New Super admin") {
		t.Fatalf("subject = %q", h.mail.notices[0].Subject)
	}
	_ = ctx
}

func TestAuditPageFiltersAndMasks(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	app, _ := rolesApp(h)
	super := h.member(t, access.RoleSuperAdmin, "9000000108", "s@example.test")
	ops := h.member(t, access.RoleOpsManager, "9000000109", "o@example.test")

	old := time.Date(2026, 12, 1, 10, 0, 0, 0, ist)
	mustWrite := func(e access.Entry) {
		if err := h.repo.WriteAudit(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(access.Entry{At: old, StaffID: ops.ID, Action: "city.update", TargetType: "city", TargetID: "c1"})
	mustWrite(access.Entry{At: time.Now(), StaffID: super.ID, Action: "withdrawal.update", TargetType: "withdrawal", TargetID: "w1",
		After: json.RawMessage(`{"account_number":"123456789012","holder":"A","note":"call 9876543210","password":"x1"}`)})

	// Custom role with audit.view still can't read it: Super admin only
	_, out, _ := do(t, app, http.MethodPost, "/api/admin/roles", super.UserID, map[string]any{"name": "Auditor", "permissions": []string{"audit.view", "dashboard.view"}})
	_ = out
	auditor := h.member(t, "auditor", "9000000110", "au@example.test")
	if code, _, _ := do(t, app, http.MethodGet, "/api/admin/audit-log", auditor.UserID, nil); code != 403 {
		t.Fatalf("custom audit.view role read the log: %d", code)
	}
	if code, _, _ := do(t, app, http.MethodGet, "/api/admin/audit-log", ops.UserID, nil); code != 403 {
		t.Fatalf("ops read the log: %d", code)
	}

	code, out, raw := do(t, app, http.MethodGet, "/api/admin/audit-log?staff_id="+ops.ID, super.UserID, nil)
	// two rows: the city change and the refused read above
	if code != 200 || len(out["entries"].([]any)) != 2 || !strings.Contains(raw, `"staff_name":"Staff 0109"`) {
		t.Fatalf("staff filter: %d %s", code, raw)
	}
	if _, out, _ = do(t, app, http.MethodGet, "/api/admin/audit-log?from=2026-12-01&to=2026-12-01", super.UserID, nil); len(out["entries"].([]any)) != 1 {
		t.Fatalf("date filter: %v", out["entries"])
	}
	if _, out, _ = do(t, app, http.MethodGet, "/api/admin/audit-log?to=2026-11-30", super.UserID, nil); len(out["entries"].([]any)) != 0 {
		t.Fatalf("date before: %v", out["entries"])
	}
	_, _, raw = do(t, app, http.MethodGet, "/api/admin/audit-log?action=withdrawal.update", super.UserID, nil)
	for _, leak := range []string{"123456789012", "9876543210", `"x1"`} {
		if strings.Contains(raw, leak) {
			t.Fatalf("leaked %s: %s", leak, raw)
		}
	}
	if !strings.Contains(raw, "****9012") || !strings.Contains(raw, "****3210") {
		t.Fatalf("not masked as expected: %s", raw)
	}
	// Paging: one per page
	_, out, _ = do(t, app, http.MethodGet, "/api/admin/audit-log?limit=1", super.UserID, nil)
	if out["has_more"] != true {
		t.Fatalf("has_more = %v", out["has_more"])
	}
	next := int64(out["next_before_id"].(float64))
	_, out, _ = do(t, app, http.MethodGet, "/api/admin/audit-log?limit=1&before_id="+itoa64(next), super.UserID, nil)
	if len(out["entries"].([]any)) != 1 {
		t.Fatalf("second page: %v", out)
	}

	// CSV: masked, formula-safe, and the download is audited
	code, _, raw = do(t, app, http.MethodGet, "/api/admin/audit-log/export", super.UserID, nil)
	if code != 200 || strings.Contains(raw, "123456789012") || !strings.Contains(raw, "city.update") {
		t.Fatalf("export: %d %s", code, raw)
	}
	if rows, _ := h.repo.ListAudit(ctx, AuditFilter{Action: "audit.export"}); len(rows) != 1 {
		t.Fatalf("export not audited: %+v", rows)
	}
	if csvCell("=HYPERLINK(1)") != "'=HYPERLINK(1)" || csvCell("plain") != "plain" {
		t.Fatal("csvCell")
	}
}

func TestHomeCountsFollowPermissions(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	home := &HomeApi{repo: h.repo}
	// Postgres-only permissions (the test has no Mongo)
	g := access.Grant{RoleKey: "custom", Perms: []access.Permission{access.WorkersVerify, access.PayoutsManage,
		access.DisputesResolve, access.BookingsView, access.StaffManage, access.AuditView, access.AdsManage}}
	h.member(t, access.RoleSuperAdmin, "9000000111", "s@example.test")
	got := map[string]int64{}
	for _, c := range home.counts(ctx, g) {
		got[c.Key] = c.Count
	}
	want := []string{"worker_kyc_pending", "recruiter_ads_review", "withdrawals_waiting", "topup_refunds_waiting",
		"referral_payouts_owed", "disputes_open", "bookings_dispatching", "bookings_accepted", "bookings_in_progress",
		"staff_online", "staff_active", "denied_today"}
	for _, k := range want {
		if _, ok := got[k]; !ok {
			t.Errorf("missing %s (query failed?)", k)
		}
	}
	if len(got) != len(want) || got["staff_active"] != 1 {
		t.Fatalf("counts = %v", got)
	}
	// A role without these permissions gets none of them
	if c := home.counts(ctx, access.Grant{RoleKey: "x", Perms: []access.Permission{access.DashboardView}}); len(c) != 0 {
		t.Fatalf("dashboard-only counts = %v", c)
	}
	if !slices.ContainsFunc(homeCounters, func(hc homeCounter) bool { return hc.key == "companies_pending" }) {
		t.Fatal("companies counter missing")
	}
}

func TestMaskJSON(t *testing.T) {
	in := `{"bank":{"account_number":"000123456789","ifsc":"HDFC0001"},"aadhaar":"1234 5678 9012","list":["9999888877"],"amount":250000,"companyName":"Acme"}`
	out := string(maskJSON(json.RawMessage(in)))
	for _, leak := range []string{"000123456789", "1234 5678 9012", "9999888877"} {
		if strings.Contains(out, leak) {
			t.Fatalf("leaked %s in %s", leak, out)
		}
	}
	ids := `{"staff_id":"29dfef46-38e2-4e5d-97a4-123456789012","user":"64f1a2b3c4d5e6f7a8b9c0d1"}`
	if got := string(maskJSON(json.RawMessage(ids))); got != ids {
		t.Fatalf("ids changed: %s", got)
	}
	if !strings.Contains(out, "Acme") || !strings.Contains(out, "250000") || !strings.Contains(out, "HDFC0001") {
		t.Fatalf("masked too much: %s", out)
	}
}

func itoa64(n int64) string { b, _ := json.Marshal(n); return string(b) }
