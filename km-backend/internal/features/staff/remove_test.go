package staff

import (
	"context"
	"net/http"
	"testing"

	"km-backend/internal/access"
	"km-backend/internal/config"

	"github.com/gofiber/fiber/v2"
)

func manageApp(h *harness) *fiber.App {
	m := &ManageApi{repo: h.repo, accounts: h.accounts, mailer: h.mail, cfg: &config.Config{FrontendURL: "https://example.test"}, goAsync: func(f func()) { f() }}
	app := fiber.New()
	perm := access.RequirePermission(access.StaffManage)
	app.Post("/api/admin/staff/:id/disable", staffSignIn(h), perm, m.disable)
	app.Post("/api/admin/staff/:id/enable", staffSignIn(h), perm, m.enable)
	app.Post("/api/admin/staff/:id/remove", staffSignIn(h), perm, m.remove)
	app.Put("/api/admin/staff/:id/name", staffSignIn(h), perm, m.setName)
	return app
}

func TestRemoveFromTeamAndInviteAgain(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	super := h.member(t, access.RoleSuperAdmin, "9000000301", "boss@example.test")
	gone := h.member(t, access.RoleSupportAgent, "9000000302", "left@example.test")
	app := manageApp(h)
	path := "/api/admin/staff/" + gone.ID

	// Rename
	if code, out, raw := do(t, app, http.MethodPut, path+"/name", super.UserID, map[string]string{"name": "  Ravi   Kumar "}); code != 200 || out["name"] != "Ravi Kumar" {
		t.Fatalf("rename: %d %s", code, raw)
	}
	// Not before they are disabled
	if code, out, _ := do(t, app, http.MethodPost, path+"/remove", super.UserID, map[string]string{"confirm_name": "Ravi Kumar"}); code == 200 || out["code"] != "STAFF_NOT_DISABLED" {
		t.Fatalf("removed an active member: %d %v", code, out)
	}
	if code, _, raw := do(t, app, http.MethodPost, path+"/disable", super.UserID, nil); code != 200 {
		t.Fatalf("disable: %d %s", code, raw)
	}
	// The name must match
	if code, out, _ := do(t, app, http.MethodPost, path+"/remove", super.UserID, map[string]string{"confirm_name": "Ravi"}); code == 200 || out["code"] != "STAFF_NAME_MISMATCH" {
		t.Fatalf("wrong name accepted: %d %v", code, out)
	}
	code, out, raw := do(t, app, http.MethodPost, path+"/remove", super.UserID, map[string]string{"confirm_name": "ravi kumar", "reason": "Left the company"})
	if code != 200 || out["status"] != "removed" || out["email"] != "" || out["removed_at"] == nil {
		t.Fatalf("remove: %d %s", code, raw)
	}
	if h.accounts.admins[gone.UserID] {
		t.Fatal("the admin label stayed on the removed member's account")
	}
	if _, err := h.repo.Grant(ctx, gone.UserID); err == nil {
		t.Fatal("a removed member still has access")
	}
	// Removed people can't be enabled or changed; they are invited again instead
	if code, out, _ := do(t, app, http.MethodPost, path+"/enable", super.UserID, nil); code == 200 || out["code"] != "STAFF_REMOVED" {
		t.Fatalf("enabled a removed member: %d %v", code, out)
	}
	// Sign-in looks like any number that is not staff (no SMS to them)
	if _, err := h.auth.Start(ctx, "9000000302"); err != nil {
		t.Fatal(err)
	}
	if h.sms.last("9000000302") != "" {
		t.Fatal("a removed member was sent a sign-in code")
	}
	var audit int64
	h.pg.DB.Raw(`SELECT count(*) FROM audit_log WHERE action = 'staff.remove' AND target_id = ? AND reason = 'Left the company'`, gone.ID).Scan(&audit)
	if audit != 1 {
		t.Fatalf("audit rows: %d", audit)
	}

	// The freed email can be used by someone else, and the same mobile can be invited back
	token := h.invite(t, "back@example.test", access.RoleFinance, InviteLife)
	id, err := h.auth.StartJoin(ctx, token, "9000000302")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.auth.VerifySMS(ctx, id, h.sms.last("9000000302"), Client{}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.auth.VerifyEmail(ctx, id, h.mail.codes["back@example.test"], Client{}); err != nil {
		t.Fatal(err)
	}
	back, _ := h.repo.MemberByUserID(ctx, gone.UserID)
	if back == nil || back.ID != gone.ID || back.Status != "active" || back.RoleKey != access.RoleFinance ||
		back.Email != "back@example.test" || back.RemovedAt != nil || !h.accounts.admins[gone.UserID] {
		t.Fatalf("back on the team: %+v", back)
	}
}

func TestCantRemoveYourself(t *testing.T) {
	h := newHarness(t)
	super := h.member(t, access.RoleSuperAdmin, "9000000311", "a@example.test")
	h.member(t, access.RoleSuperAdmin, "9000000312", "b@example.test")
	app := manageApp(h)
	if code, out, _ := do(t, app, http.MethodPost, "/api/admin/staff/"+super.ID+"/remove", super.UserID, map[string]string{"confirm_name": super.Name}); code == 200 || out["code"] != "STAFF_SELF_FORBIDDEN" {
		t.Fatalf("removed self: %d %v", code, out)
	}
}
