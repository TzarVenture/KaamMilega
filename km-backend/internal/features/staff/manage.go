package staff

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"km-backend/internal/access"
	"km-backend/internal/common/api"
	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/features/notification"

	"github.com/gofiber/fiber/v2"
)

// The Staff page (phase A02): invite, change role, disable, enable, sign out, sessions, and the
// "login required" switch. Every route needs staff.manage, and on top of that:
//   - nobody changes, disables or signs out themselves;
//   - nobody invites into, or moves anyone to, a role with a permission they don't have;
//   - nobody manages a staff member whose role has a permission they don't have;
//   - only Super admin manages Super admins, and the last active Super admin stays;
//   - only Super admin turns the switch on or off.
// Every change is written to the audit log with before and after.

var (
	errSelf       = apperr.New("STAFF_SELF_FORBIDDEN", "You can't do this to your own account. Ask another Super admin.")
	errAboveYou   = apperr.New("STAFF_ABOVE_FORBIDDEN", "That role can do things your role can't, so you can't give it or manage someone who has it.")
	errSuperOnly  = apperr.New("STAFF_SUPER_FORBIDDEN", "Only a Super admin can do this.")
	errNoMember   = apperr.New("STAFF_NOT_FOUND", "This staff member was not found.")
	errRemoved    = apperr.New("STAFF_REMOVED", "This person was removed from the team. Invite them again to bring them back.")
	errBadName    = apperr.New("NAME_INVALID", "Please enter their name.")
	errNameCheck  = apperr.New("STAFF_NAME_MISMATCH", "Type their name exactly as shown to confirm.")
	errNoRole     = apperr.New("ROLE_NOT_FOUND", "This role was not found.")
	errNoInvite   = apperr.New("INVITE_NOT_FOUND", "This invite was not found or is no longer open.")
	errNoSession  = apperr.New("SESSION_NOT_FOUND", "This session was not found.")
	errBadEmail   = apperr.New("EMAIL_INVALID", "Please enter a valid email address.")
	errEmailTaken = apperr.New("EMAIL_TAKEN", "Another staff member already uses this email.")
	errNotReady   = apperr.New("STAFF_NOT_READY", "Some active staff have no email or have never used the new sign-in. They would be locked out.")
	errNeedStaff  = apperr.New("STAFF_SESSION_NEEDED", "Sign in with the new two-code sign-in first, so turning this on can't lock you out.")
)

// ManageApi serves /api/admin/staff.
type ManageApi struct {
	repo     *Repository
	accounts Accounts
	mailer   notification.Mailer
	cfg      *config.Config
	goAsync  func(func())
}

func NewManageApi(repo *Repository, accounts Accounts, mailer notification.Mailer, cfg *config.Config) api.Route {
	return &ManageApi{repo: repo, accounts: accounts, mailer: mailer, cfg: cfg, goAsync: func(f func()) { go f() }}
}

func (a *ManageApi) Setup(app *fiber.App) {
	admin := app.Group("/api/admin/staff", access.StaffAuth())
	admin.Get("/", access.RequirePermission(access.StaffManage), a.list)
	admin.Put("/login-required", access.RequirePermission(access.StaffManage), a.setLoginRequired)
	admin.Post("/invites", access.RequirePermission(access.StaffManage), a.invite)
	admin.Post("/invites/:id/resend", access.RequirePermission(access.StaffManage), a.resendInvite)
	admin.Delete("/invites/:id", access.RequirePermission(access.StaffManage), a.revokeInvite)
	admin.Delete("/sessions/:sid", access.RequirePermission(access.StaffManage), a.revokeSession)
	admin.Get("/:id/sessions", access.RequirePermission(access.StaffManage), a.sessions)
	admin.Put("/:id/role", access.RequirePermission(access.StaffManage), a.setRole)
	admin.Put("/:id/email", access.RequirePermission(access.StaffManage), a.setEmail)
	admin.Put("/:id/name", access.RequirePermission(access.StaffManage), a.setName)
	admin.Post("/:id/remove", access.RequirePermission(access.StaffManage), a.remove)
	admin.Post("/:id/disable", access.RequirePermission(access.StaffManage), a.disable)
	admin.Post("/:id/enable", access.RequirePermission(access.StaffManage), a.enable)
	admin.Post("/:id/logout", access.RequirePermission(access.StaffManage), a.forceLogout)
}

// ─── Rules ───────────────────────────────────────────────────────────────────

// canGive reports whether the actor may put someone into role: every permission of the role must
// be one the actor has, and Super admin only by Super admin.
func canGive(actor access.Grant, role *Role) error {
	if actor.RoleKey == access.RoleSuperAdmin {
		return nil
	}
	if role.Key == access.RoleSuperAdmin {
		return errSuperOnly
	}
	for _, p := range role.Perms {
		if !actor.Has(p) {
			return errAboveYou
		}
	}
	return nil
}

// canManage reports whether the actor may change this staff member at all.
func (a *ManageApi) canManage(ctx context.Context, actor access.Grant, m *Member) error {
	if m.ID == actor.StaffID {
		return errSelf
	}
	role, err := a.repo.RoleByID(ctx, m.RoleID)
	if err != nil {
		return err
	}
	if role == nil {
		return errNoRole
	}
	return canGive(actor, role)
}

// target loads the staff member in :id and checks the actor may manage them.
func (a *ManageApi) target(c *fiber.Ctx) (*Member, access.Grant, error) {
	actor, _ := access.CurrentGrant(c)
	m, err := a.repo.MemberByID(c.UserContext(), c.Params("id"))
	if err != nil {
		return nil, actor, err
	}
	if m == nil {
		return nil, actor, errNoMember
	}
	if m.Status == "removed" {
		return nil, actor, errRemoved
	}
	return m, actor, a.canManage(c.UserContext(), actor, m)
}

func memberView(m *Member) fiber.Map {
	return fiber.Map{"name": m.Name, "email": m.Email, "status": m.Status, "role": m.RoleKey}
}

// ─── Handlers ────────────────────────────────────────────────────────────────

// list godoc
// @Summary      The admin team (staff.manage)
// @Description  Staff, open invites, roles, the login-required switch and who is not ready for it.
// @Tags         Admin
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/staff [get]
func (a *ManageApi) list(c *fiber.Ctx) error {
	ctx := c.UserContext()
	members, err := a.repo.ListMembers(ctx)
	if err != nil {
		return respond(c, err)
	}
	invites, err := a.repo.OpenInvites(ctx)
	if err != nil {
		return respond(c, err)
	}
	roles, err := a.repo.Roles(ctx)
	if err != nil {
		return respond(c, err)
	}
	on, err := a.repo.LoginRequired(ctx)
	if err != nil {
		return respond(c, err)
	}
	notReady, err := a.repo.NotReady(ctx)
	if err != nil {
		return respond(c, err)
	}
	actor, _ := access.CurrentGrant(c)
	// Which roles this person may give, so the page offers only those
	givable := []string{}
	for i := range roles {
		if canGive(actor, &roles[i]) == nil {
			givable = append(givable, roles[i].ID)
		}
	}
	notReadyIDs := make([]string, len(notReady))
	for i, m := range notReady {
		notReadyIDs[i] = m.ID
	}
	return c.JSON(fiber.Map{
		"members": members, "invites": invites, "roles": roles, "givable_role_ids": givable,
		"login_required": on, "not_ready_ids": notReadyIDs,
		// staff_session: this sign-in used both codes (needed before requiring them for everyone)
		"me": fiber.Map{"staff_id": actor.StaffID, "role_key": actor.RoleKey, "staff_session": a.twoCodeSession(c)},
	})
}

// invite godoc
// @Summary      Invite a staff member (staff.manage)
// @Description  Emails a link that works once, for 48 hours.
// @Tags         Admin
// @Accept       json
// @Produce      json
// @Param        body  body  map[string]string  true  "{email, name, role_id}"
// @Success      200  {object}  Invite
// @Router       /api/admin/staff/invites [post]
func (a *ManageApi) invite(c *fiber.Ctx) error {
	var req struct {
		Email  string `json:"email"`
		Name   string `json:"name"`
		RoleID string `json:"role_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}
	ctx := c.UserContext()
	email := strings.ToLower(strings.TrimSpace(req.Email))
	name := strings.TrimSpace(req.Name)
	if !emailPattern.MatchString(email) || len(email) > 200 {
		return respond(c, errBadEmail)
	}
	if name == "" || len(name) > 100 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Please enter their name.", "code": "NAME_INVALID"})
	}
	role, err := a.repo.RoleByID(ctx, req.RoleID)
	if err != nil {
		return respond(c, err)
	}
	if role == nil {
		return respond(c, errNoRole)
	}
	actor, _ := access.CurrentGrant(c)
	if err := canGive(actor, role); err != nil {
		return respond(c, err)
	}
	if taken, err := a.repo.EmailInUse(ctx, email, ""); err != nil {
		return respond(c, err)
	} else if taken {
		return respond(c, errAlreadyStaff)
	}
	token, err := newInviteToken()
	if err != nil {
		return respond(c, err)
	}
	id, err := a.repo.CreateInvite(ctx, email, name, role.ID, hashToken(token), actor.StaffID, time.Now().Add(InviteLife))
	if err != nil {
		return respond(c, err)
	}
	if err := a.sendInvite(c, email, name, role.Name, token); err != nil {
		_, _ = a.repo.RevokeInvite(ctx, id)
		return respond(c, err)
	}
	inv, err := a.repo.InviteByID(ctx, id)
	if err != nil {
		return respond(c, err)
	}
	access.Record(c, "staff.invite", "staff_invite", id, nil, fiber.Map{"email": email, "name": name, "role": role.Key}, "")
	return c.JSON(inv)
}

// resendInvite godoc
// @Summary      Send an invite again (staff.manage)
// @Description  A new link, valid 48 hours; the old link stops working.
// @Tags         Admin
// @Produce      json
// @Param        id  path  string  true  "Invite id"
// @Success      200  {object}  Invite
// @Router       /api/admin/staff/invites/{id}/resend [post]
func (a *ManageApi) resendInvite(c *fiber.Ctx) error {
	ctx := c.UserContext()
	inv, err := a.openInviteFor(c)
	if err != nil {
		return respond(c, err)
	}
	token, err := newInviteToken()
	if err != nil {
		return respond(c, err)
	}
	ok, err := a.repo.RenewInvite(ctx, inv.ID, hashToken(token), time.Now().Add(InviteLife))
	if err != nil {
		return respond(c, err)
	}
	if !ok {
		return respond(c, errNoInvite)
	}
	if err := a.sendInvite(c, inv.Email, inv.Name, inv.RoleName, token); err != nil {
		return respond(c, err)
	}
	access.Record(c, "staff.invite_resend", "staff_invite", inv.ID, nil, fiber.Map{"email": inv.Email, "role": inv.RoleKey}, "")
	renewed, err := a.repo.InviteByID(ctx, inv.ID)
	if err != nil {
		return respond(c, err)
	}
	return c.JSON(renewed)
}

// revokeInvite godoc
// @Summary      Cancel an invite (staff.manage)
// @Tags         Admin
// @Produce      json
// @Param        id  path  string  true  "Invite id"
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/staff/invites/{id} [delete]
func (a *ManageApi) revokeInvite(c *fiber.Ctx) error {
	inv, err := a.openInviteFor(c)
	if err != nil {
		return respond(c, err)
	}
	ok, err := a.repo.RevokeInvite(c.UserContext(), inv.ID)
	if err != nil {
		return respond(c, err)
	}
	if !ok {
		return respond(c, errNoInvite)
	}
	access.Record(c, "staff.invite_cancel", "staff_invite", inv.ID, fiber.Map{"email": inv.Email, "role": inv.RoleKey}, nil, "")
	return c.JSON(fiber.Map{"message": "Invite cancelled"})
}

// openInviteFor loads the open invite in :id and checks the actor may give its role.
func (a *ManageApi) openInviteFor(c *fiber.Ctx) (*Invite, error) {
	ctx := c.UserContext()
	inv, err := a.repo.InviteByID(ctx, c.Params("id"))
	if err != nil {
		return nil, err
	}
	if inv == nil || inv.AcceptedAt != nil || inv.RevokedAt != nil {
		return nil, errNoInvite
	}
	role, err := a.repo.RoleByID(ctx, inv.RoleID)
	if err != nil {
		return nil, err
	}
	if role == nil {
		return nil, errNoRole
	}
	actor, _ := access.CurrentGrant(c)
	return inv, canGive(actor, role)
}

func (a *ManageApi) sendInvite(c *fiber.Ctx, email, name, roleName, token string) error {
	// The token rides in the #fragment, which browsers never send to a server or write to its logs
	link := strings.TrimRight(a.cfg.FrontendURL, "/") + "/admin/join#token=" + token
	err := a.mailer.SendStaffNotice(notification.StaffNoticeParams{
		ToEmail:  email,
		Name:     firstName(name),
		Subject:  "You're invited to the Kaam Milega admin team",
		Intro:    "You have been invited to join the Kaam Milega admin team as " + roleName + ". Open the link below, confirm your mobile number and this email address with a code each, and you're in.",
		Rows:     [][2]string{{"Role", roleName}, {"Email", email}, {"Link works for", "48 hours, once"}},
		CTAURL:   link,
		CTALabel: "Join the admin team",
		Note:     "If you weren't expecting this, you can ignore this email.",
	})
	if err != nil {
		log.Printf("staff: sending an invite: %v", err)
		return errSendFailed
	}
	if a.cfg.Environment != "production" {
		log.Printf("staff invite link for %s: %s (shown outside production only)", email, link)
	}
	return nil
}

// setRole godoc
// @Summary      Change a staff member's role (staff.manage)
// @Tags         Admin
// @Accept       json
// @Produce      json
// @Param        id    path  string             true  "Staff id"
// @Param        body  body  map[string]string  true  "{role_id}"
// @Success      200  {object}  Member
// @Router       /api/admin/staff/{id}/role [put]
func (a *ManageApi) setRole(c *fiber.Ctx) error {
	var req struct {
		RoleID string `json:"role_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}
	m, actor, err := a.target(c)
	if err != nil {
		return respond(c, err)
	}
	ctx := c.UserContext()
	role, err := a.repo.RoleByID(ctx, req.RoleID)
	if err != nil {
		return respond(c, err)
	}
	if role == nil {
		return respond(c, errNoRole)
	}
	if err := canGive(actor, role); err != nil {
		return respond(c, err)
	}
	if role.ID == m.RoleID {
		return c.JSON(m)
	}
	if err := a.repo.SetRole(ctx, m, role); err != nil {
		return respond(c, err)
	}
	access.Forget(m.UserID)
	a.alertRoleChange(c, m, role)
	return a.recordAndReturn(c, "staff.role_change", m, "")
}

// setEmail godoc
// @Summary      Set a staff member's email (staff.manage)
// @Description  The email receives the second sign-in code.
// @Tags         Admin
// @Accept       json
// @Produce      json
// @Param        id    path  string             true  "Staff id"
// @Param        body  body  map[string]string  true  "{email}"
// @Success      200  {object}  Member
// @Router       /api/admin/staff/{id}/email [put]
func (a *ManageApi) setEmail(c *fiber.Ctx) error {
	var req struct {
		Email string `json:"email"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}
	m, _, err := a.target(c)
	if err != nil {
		return respond(c, err)
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !emailPattern.MatchString(email) || len(email) > 200 {
		return respond(c, errBadEmail)
	}
	ctx := c.UserContext()
	if taken, err := a.repo.EmailInUse(ctx, email, m.ID); err != nil {
		return respond(c, err)
	} else if taken {
		return respond(c, errEmailTaken)
	}
	if err := a.repo.SetEmail(ctx, m.ID, email); err != nil {
		return respond(c, err)
	}
	// Sessions signed in with the old email's code end, so the new address is what counts
	if err := a.signOutEverywhere(ctx, m); err != nil {
		return respond(c, err)
	}
	return a.recordAndReturn(c, "staff.email_change", m, "")
}

// disable godoc
// @Summary      Disable a staff member (staff.manage)
// @Description  Ends every session at once. The last active Super admin can't be disabled.
// @Tags         Admin
// @Produce      json
// @Param        id  path  string  true  "Staff id"
// @Success      200  {object}  Member
// @Router       /api/admin/staff/{id}/disable [post]
func (a *ManageApi) disable(c *fiber.Ctx) error {
	return a.setStatus(c, "disabled", "staff.disable")
}

// enable godoc
// @Summary      Enable a disabled staff member (staff.manage)
// @Tags         Admin
// @Produce      json
// @Param        id  path  string  true  "Staff id"
// @Success      200  {object}  Member
// @Router       /api/admin/staff/{id}/enable [post]
func (a *ManageApi) enable(c *fiber.Ctx) error {
	return a.setStatus(c, "active", "staff.enable")
}

func (a *ManageApi) setStatus(c *fiber.Ctx, status, action string) error {
	m, _, err := a.target(c)
	if err != nil {
		return respond(c, err)
	}
	if m.Status == status {
		return c.JSON(m)
	}
	ctx := c.UserContext()
	if err := a.repo.SetStatus(ctx, m, status); err != nil {
		return respond(c, err)
	}
	access.Forget(m.UserID)
	if status != "active" {
		// Only the staff sessions end: the person's own member account is not touched
		if _, err := a.repo.RevokeStaffSessions(ctx, m.ID); err != nil {
			log.Printf("staff: ending a disabled staff member's sessions: %v", err)
		}
	}
	return a.recordAndReturn(c, action, m, "")
}

// setName godoc
// @Summary      Change a staff member's name (staff.manage)
// @Tags         Admin
// @Accept       json
// @Produce      json
// @Param        id    path  string             true  "Staff id"
// @Param        body  body  map[string]string  true  "{name}"
// @Success      200  {object}  Member
// @Router       /api/admin/staff/{id}/name [put]
func (a *ManageApi) setName(c *fiber.Ctx) error {
	var req struct {
		Name string `json:"name"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}
	name := strings.Join(strings.Fields(req.Name), " ")
	if name == "" || len(name) > 100 {
		return respond(c, errBadName)
	}
	m, _, err := a.target(c)
	if err != nil {
		return respond(c, err)
	}
	if name == m.Name {
		return c.JSON(m)
	}
	if err := a.repo.SetName(c.UserContext(), m.ID, name); err != nil {
		return respond(c, err)
	}
	return a.recordAndReturn(c, "staff.rename", m, "")
}

// remove godoc
// @Summary      Remove a disabled staff member from the team (staff.manage)
// @Description  The person must be disabled first, and the request repeats their name to confirm.
// @Description  The row stays for the audit log; the email is freed and the mobile can be invited again.
// @Tags         Admin
// @Accept       json
// @Produce      json
// @Param        id    path  string             true  "Staff id"
// @Param        body  body  map[string]string  true  "{confirm_name, reason}"
// @Success      200  {object}  Member
// @Router       /api/admin/staff/{id}/remove [post]
func (a *ManageApi) remove(c *fiber.Ctx) error {
	var req struct {
		ConfirmName string `json:"confirm_name"`
		Reason      string `json:"reason"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}
	m, actor, err := a.target(c)
	if err != nil {
		return respond(c, err)
	}
	if m.Status != "disabled" {
		return respond(c, errNotDisabled)
	}
	if !strings.EqualFold(strings.Join(strings.Fields(req.ConfirmName), " "), strings.Join(strings.Fields(m.Name), " ")) {
		return respond(c, errNameCheck)
	}
	ctx := c.UserContext()
	if err := a.repo.Remove(ctx, m.ID, actor.StaffID); err != nil {
		return respond(c, err)
	}
	access.Forget(m.UserID)
	// The admin label goes too: it marked a team member's account. Their member account stays.
	if err := a.accounts.RevokeAdmin(ctx, m.UserID); err != nil {
		log.Printf("staff: taking the admin label off a removed staff member: %v", err)
	}
	return a.recordAndReturn(c, "staff.remove", m, truncate(strings.TrimSpace(req.Reason), 500))
}

// forceLogout godoc
// @Summary      Sign a staff member out everywhere (staff.manage)
// @Tags         Admin
// @Produce      json
// @Param        id  path  string  true  "Staff id"
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/staff/{id}/logout [post]
func (a *ManageApi) forceLogout(c *fiber.Ctx) error {
	m, _, err := a.target(c)
	if err != nil {
		return respond(c, err)
	}
	if err := a.signOutEverywhere(c.UserContext(), m); err != nil {
		return respond(c, err)
	}
	access.Record(c, "staff.force_logout", "staff", m.ID, nil, nil, "")
	return c.JSON(fiber.Map{"message": "Signed out everywhere"})
}

// signOutEverywhere ends every staff session of m. Their member account stays signed in: it is
// a separate sign-in that never opens the admin area.
func (a *ManageApi) signOutEverywhere(ctx context.Context, m *Member) error {
	_, err := a.repo.RevokeStaffSessions(ctx, m.ID)
	return err
}

// sessions godoc
// @Summary      A staff member's recent sessions (staff.manage)
// @Tags         Admin
// @Produce      json
// @Param        id  path  string  true  "Staff id"
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/staff/{id}/sessions [get]
func (a *ManageApi) sessions(c *fiber.Ctx) error {
	ctx := c.UserContext()
	m, err := a.repo.MemberByID(ctx, c.Params("id"))
	if err != nil {
		return respond(c, err)
	}
	if m == nil {
		return respond(c, errNoMember)
	}
	rows, err := a.repo.ListSessions(ctx, m.ID)
	if err != nil {
		return respond(c, err)
	}
	return c.JSON(fiber.Map{"sessions": rows})
}

// revokeSession godoc
// @Summary      End one staff session (staff.manage)
// @Tags         Admin
// @Produce      json
// @Param        sid  path  string  true  "Session id"
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/staff/sessions/{sid} [delete]
func (a *ManageApi) revokeSession(c *fiber.Ctx) error {
	ctx := c.UserContext()
	info, err := a.repo.SessionByID(ctx, c.Params("sid"))
	if err != nil {
		return respond(c, err)
	}
	if info == nil {
		return respond(c, errNoSession)
	}
	m, err := a.repo.MemberByID(ctx, info.StaffID)
	if err != nil {
		return respond(c, err)
	}
	if m == nil {
		return respond(c, errNoMember)
	}
	actor, _ := access.CurrentGrant(c)
	if err := a.canManage(ctx, actor, m); err != nil {
		return respond(c, err)
	}
	if _, err := a.repo.RevokeSession(ctx, info.ID); err != nil {
		return respond(c, err)
	}
	access.Record(c, "staff.session_end", "staff_session", info.ID, nil, fiber.Map{"staff_id": m.ID}, "")
	return c.JSON(fiber.Map{"message": "Session ended"})
}

// setLoginRequired godoc
// @Summary      Turn the staff sign-in requirement on or off (Super admin)
// @Description  On: admin pages accept only the two-code staff sign-in. Turning it on needs every active staff member to have an email and one staff sign-in.
// @Tags         Admin
// @Accept       json
// @Produce      json
// @Param        body  body  map[string]bool  true  "{on}"
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/staff/login-required [put]
func (a *ManageApi) setLoginRequired(c *fiber.Ctx) error {
	var req struct {
		On bool `json:"on"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}
	actor, _ := access.CurrentGrant(c)
	if actor.RoleKey != access.RoleSuperAdmin {
		return respond(c, errSuperOnly)
	}
	ctx := c.UserContext()
	before, err := a.repo.LoginRequired(ctx)
	if err != nil {
		return respond(c, err)
	}
	if req.On {
		if !a.twoCodeSession(c) {
			return respond(c, errNeedStaff)
		}
		notReady, err := a.repo.NotReady(ctx)
		if err != nil {
			return respond(c, err)
		}
		if len(notReady) > 0 {
			names := make([]string, len(notReady))
			for i, m := range notReady {
				names[i] = m.Name
			}
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": errNotReady.Message, "code": errNotReady.Code, "names": names})
		}
	}
	if err := a.repo.SetLoginRequired(ctx, req.On, actor.StaffID); err != nil {
		return respond(c, err)
	}
	if req.On {
		// Sessions opened with the SMS code alone end now (CheckSession also refuses them)
		if n, err := a.repo.RevokeSingleFactorSessions(ctx); err != nil {
			log.Printf("staff: ending single-code sessions: %v", err)
		} else if n > 0 {
			log.Printf("staff: ended %d single-code sessions", n)
		}
	}
	access.Record(c, "staff.login_required", "staff_settings", "login_required", fiber.Map{"on": before}, fiber.Map{"on": req.On}, "")
	return c.JSON(fiber.Map{"login_required": req.On})
}

// recordAndReturn audits a change to a staff member (before from m, after reloaded) and answers
// with the member as they are now.
func (a *ManageApi) recordAndReturn(c *fiber.Ctx, action string, before *Member, reason string) error {
	after, err := a.repo.MemberByID(c.UserContext(), before.ID)
	if err != nil || after == nil {
		if err == nil {
			err = errors.New("staff member vanished")
		}
		return respond(c, err)
	}
	access.Record(c, action, "staff", before.ID, memberView(before), memberView(after), reason)
	return c.JSON(after)
}

// alertRoleChange emails Super admins that a staff member moved to another role, with a sharper
// subject when they became Super admin.
func (a *ManageApi) alertRoleChange(c *fiber.Ctx, m *Member, to *Role) {
	name := m.Name
	if name == "" {
		name = "A staff member"
	}
	subject := "Staff role changed: " + name + " is now " + to.Name
	intro := name + " was moved to another admin role."
	if to.Key == access.RoleSuperAdmin {
		subject = "New Super admin: " + name
		intro = name + " was made a Super admin. Super admins can do everything in the admin area, including managing staff and roles."
	}
	rows := [][2]string{{"Staff member", name}, {"From", m.RoleName}, {"To", to.Name}, {"Changed by", actorName(c, a.repo)}}
	alertSupers(a.goAsync, a.repo, a.mailer, a.cfg, subject, intro, rows, "/admin/staff", "Open the Staff page")
}

// twoCodeSession reports whether this request's staff session was opened with both codes (not the
// SMS code alone).
func (a *ManageApi) twoCodeSession(c *fiber.Ctx) bool {
	sess := access.CurrentStaffSession(c)
	if sess == nil {
		return false
	}
	info, err := a.repo.SessionByID(c.UserContext(), sess.ID)
	return err == nil && info != nil && !info.SingleFactor
}
