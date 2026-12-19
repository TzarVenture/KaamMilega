package staff

import (
	"context"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"km-backend/internal/access"
	"km-backend/internal/common/api"
	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/features/notification"
	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
)

// The roles grid (phase A03): list roles with their permissions, create custom roles, change a
// role's permissions and delete an unused custom role. Every route needs roles.manage, and:
//   - the Super admin role can't be changed or deleted: it always has every permission;
//   - nobody changes their own role (that would let them give themselves more);
//   - nobody changes a role that has a permission they lack, or adds a permission they lack;
//   - system roles and roles in use (staff or open invites) can't be deleted.
// Every change is written to the audit log with before and after, and emailed to Super admins.

var (
	errSuperRoleLocked = apperr.New("ROLE_LOCKED_FORBIDDEN", "The Super admin role always has every permission and can't be changed.")
	errOwnRole         = apperr.New("ROLE_SELF_FORBIDDEN", "You can't change your own role. Ask a Super admin.")
	errSystemRole      = apperr.New("ROLE_SYSTEM_FORBIDDEN", "Built-in roles can't be deleted. You can change their permissions instead.")
	errRoleInUse       = apperr.New("ROLE_IN_USE", "Staff or open invites still use this role. Move them to another role first.")
	errRoleName        = apperr.New("ROLE_NAME_INVALID", "Please give the role a name of 2 to 60 characters.")
	errRoleNameTaken   = apperr.New("ROLE_NAME_TAKEN", "Another role already has this name.")
	errRoleDescription = apperr.New("ROLE_DESCRIPTION_INVALID", "Please keep the description under 200 characters.")
	errUnknownPerm     = apperr.New("PERMISSION_UNKNOWN", "One of the permissions is not known. Refresh the page and try again.")
)

// RolesApi serves /api/admin/roles.
type RolesApi struct {
	repo    *Repository
	mailer  notification.Mailer
	cfg     *config.Config
	goAsync func(func())
}

func NewRolesApi(repo *Repository, mailer notification.Mailer, cfg *config.Config) api.Route {
	return &RolesApi{repo: repo, mailer: mailer, cfg: cfg, goAsync: func(f func()) { go f() }}
}

func (a *RolesApi) Setup(app *fiber.App) {
	admin := app.Group("/api/admin/roles", middleware.AuthMiddleware(a.cfg.JWTSecret), middleware.RequireRole("admin"))
	admin.Get("/", access.RequirePermission(access.RolesManage), a.list)
	admin.Post("/", access.RequirePermission(access.RolesManage), a.create)
	admin.Put("/:id", access.RequirePermission(access.RolesManage), a.update)
	admin.Delete("/:id", access.RequirePermission(access.RolesManage), a.remove)
}

// ─── Rules ───────────────────────────────────────────────────────────────────

// canEditRole reports whether the actor may change (or delete) this role at all.
func canEditRole(actor access.Grant, role *Role) error {
	if role.Key == access.RoleSuperAdmin {
		return errSuperRoleLocked
	}
	if role.Key == actor.RoleKey {
		return errOwnRole
	}
	for _, p := range role.Perms {
		if !actor.Has(p) {
			return errAboveYou
		}
	}
	return nil
}

// checkPerms checks every permission is known and one the actor has, and returns them in order.
func checkPerms(actor access.Grant, keys []string) ([]access.Permission, error) {
	perms := make([]access.Permission, 0, len(keys))
	for _, k := range keys {
		p := access.Permission(k)
		if !slices.Contains(access.All, p) {
			return nil, errUnknownPerm
		}
		if !actor.Has(p) {
			return nil, errAboveYou
		}
		perms = append(perms, p)
	}
	return sortPerms(perms), nil
}

type roleInput struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

// clean trims and checks the name and description.
func (in *roleInput) clean() error {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	in.Description = strings.TrimSpace(in.Description)
	if n := utf8.RuneCountInString(in.Name); n < 2 || n > 60 {
		return errRoleName
	}
	if utf8.RuneCountInString(in.Description) > 200 {
		return errRoleDescription
	}
	return nil
}

func roleView(r *Role) fiber.Map {
	return fiber.Map{"key": r.Key, "name": r.Name, "description": r.Description, "permissions": r.Perms}
}

// ─── Handlers ────────────────────────────────────────────────────────────────

// list godoc
// @Summary      Roles and their permissions (roles.manage)
// @Description  Every role with its permissions and usage, the permission list, and which roles the caller may change.
// @Tags         Admin
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/roles [get]
func (a *RolesApi) list(c *fiber.Ctx) error {
	ctx := c.UserContext()
	roles, err := a.repo.RoleDetails(ctx)
	if err != nil {
		return respond(c, err)
	}
	perms, err := a.repo.PermissionList(ctx)
	if err != nil {
		return respond(c, err)
	}
	actor, _ := access.CurrentGrant(c)
	editable := map[string]string{} // role id -> why not ("" = may change)
	for i := range roles {
		reason := ""
		if err := canEditRole(actor, &roles[i].Role); err != nil {
			reason = err.Error()
		}
		editable[roles[i].ID] = reason
	}
	mine := actor.Perms
	if actor.RoleKey == access.RoleSuperAdmin {
		mine = access.All
	}
	return c.JSON(fiber.Map{
		"roles": roles, "permissions": perms, "locked": editable,
		"me": fiber.Map{"role_key": actor.RoleKey, "permissions": mine},
	})
}

// create godoc
// @Summary      Create a custom role (roles.manage)
// @Tags         Admin
// @Accept       json
// @Produce      json
// @Param        body  body  roleInput  true  "{name, description, permissions}"
// @Success      200  {object}  RoleDetail
// @Router       /api/admin/roles [post]
func (a *RolesApi) create(c *fiber.Ctx) error {
	var in roleInput
	if err := c.BodyParser(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}
	if err := in.clean(); err != nil {
		return respond(c, err)
	}
	actor, _ := access.CurrentGrant(c)
	perms, err := checkPerms(actor, in.Permissions)
	if err != nil {
		return respond(c, err)
	}
	ctx := c.UserContext()
	if taken, err := a.repo.RoleNameTaken(ctx, in.Name, ""); err != nil {
		return respond(c, err)
	} else if taken {
		return respond(c, errRoleNameTaken)
	}
	id, err := a.repo.CreateRole(ctx, in.Name, in.Description, perms, actor.StaffID)
	if err != nil {
		return respond(c, err)
	}
	role, err := a.repo.RoleDetailByID(ctx, id)
	if err != nil || role == nil {
		return respond(c, err)
	}
	access.Record(c, "role.create", "staff_role", id, nil, roleView(&role.Role), "")
	a.alertRole(c, "New admin role: "+role.Name, "A new admin role was created.", role, nil, role.Perms)
	return c.JSON(role)
}

// update godoc
// @Summary      Change a role's name, description and permissions (roles.manage)
// @Description  Applies to everyone with the role within 15 seconds.
// @Tags         Admin
// @Accept       json
// @Produce      json
// @Param        id    path  string     true  "Role id"
// @Param        body  body  roleInput  true  "{name, description, permissions}"
// @Success      200  {object}  RoleDetail
// @Router       /api/admin/roles/{id} [put]
func (a *RolesApi) update(c *fiber.Ctx) error {
	var in roleInput
	if err := c.BodyParser(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}
	if err := in.clean(); err != nil {
		return respond(c, err)
	}
	ctx := c.UserContext()
	before, err := a.repo.RoleDetailByID(ctx, c.Params("id"))
	if err != nil {
		return respond(c, err)
	}
	if before == nil {
		return respond(c, errNoRole)
	}
	actor, _ := access.CurrentGrant(c)
	if err := canEditRole(actor, &before.Role); err != nil {
		return respond(c, err)
	}
	perms, err := checkPerms(actor, in.Permissions)
	if err != nil {
		return respond(c, err)
	}
	if taken, err := a.repo.RoleNameTaken(ctx, in.Name, before.ID); err != nil {
		return respond(c, err)
	} else if taken {
		return respond(c, errRoleNameTaken)
	}
	if err := a.repo.UpdateRole(ctx, before.ID, in.Name, in.Description, perms); err != nil {
		return respond(c, err)
	}
	// Everyone with this role gets the new permissions on their next request here (other servers
	// within 15 s)
	access.ForgetAll()
	after, err := a.repo.RoleDetailByID(ctx, before.ID)
	if err != nil || after == nil {
		return respond(c, err)
	}
	access.Record(c, "role.update", "staff_role", before.ID, roleView(&before.Role), roleView(&after.Role), "")
	if !slices.Equal(before.Perms, after.Perms) {
		a.alertRole(c, "Admin role changed: "+after.Name, "The permissions of an admin role were changed. Everyone with this role has the new permissions within 15 seconds.",
			after, before.Perms, after.Perms)
	}
	return c.JSON(after)
}

// remove godoc
// @Summary      Delete a custom role nobody uses (roles.manage)
// @Tags         Admin
// @Produce      json
// @Param        id  path  string  true  "Role id"
// @Success      200  {object}  map[string]interface{}
// @Router       /api/admin/roles/{id} [delete]
func (a *RolesApi) remove(c *fiber.Ctx) error {
	ctx := c.UserContext()
	role, err := a.repo.RoleDetailByID(ctx, c.Params("id"))
	if err != nil {
		return respond(c, err)
	}
	if role == nil {
		return respond(c, errNoRole)
	}
	actor, _ := access.CurrentGrant(c)
	if err := canEditRole(actor, &role.Role); err != nil {
		return respond(c, err)
	}
	ok, err := a.repo.DeleteRole(ctx, role.ID)
	if err != nil {
		return respond(c, err)
	}
	if !ok {
		return respond(c, errNoRole)
	}
	access.ForgetAll()
	access.Record(c, "role.delete", "staff_role", role.ID, roleView(&role.Role), nil, "")
	return c.JSON(fiber.Map{"message": "Role deleted"})
}

// ─── Alerts ──────────────────────────────────────────────────────────────────

// alertRole emails Super admins about a role being created or its permissions changed.
func (a *RolesApi) alertRole(c *fiber.Ctx, subject, intro string, role *RoleDetail, before, after []access.Permission) {
	rows := [][2]string{{"Role", role.Name}, {"Changed by", actorName(c, a.repo)}}
	if added := permDiff(after, before); added != "" {
		rows = append(rows, [2]string{"Added", added})
	}
	if removed := permDiff(before, after); removed != "" {
		rows = append(rows, [2]string{"Removed", removed})
	}
	rows = append(rows, [2]string{"People with this role", strconv.Itoa(role.Members)})
	alertSupers(a.goAsync, a.repo, a.mailer, a.cfg, subject, intro, rows, "/admin/roles", "Open the Roles page")
}

// permDiff lists the permissions in a that are not in b, comma separated.
func permDiff(a, b []access.Permission) string {
	var out []string
	for _, p := range a {
		if !slices.Contains(b, p) {
			out = append(out, string(p))
		}
	}
	return strings.Join(out, ", ")
}

// actorName is the signed-in staff member's name, for alert emails.
func actorName(c *fiber.Ctx, repo *Repository) string {
	g, _ := access.CurrentGrant(c)
	if m, err := repo.MemberByID(c.UserContext(), g.StaffID); err == nil && m != nil && m.Name != "" {
		return m.Name + " (" + m.RoleName + ")"
	}
	return "A staff member"
}

// alertSupers emails every active Super admin who has an email, in the background. A failure is
// only logged: the change already happened and is in the audit log.
func alertSupers(goAsync func(func()), repo *Repository, mailer notification.Mailer, cfg *config.Config,
	subject, intro string, rows [][2]string, path, ctaLabel string) {
	if mailer == nil {
		return
	}
	if goAsync == nil {
		goAsync = func(f func()) { go f() }
	}
	at := time.Now()
	goAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		supers, err := repo.SuperAdminEmails(ctx)
		if err != nil {
			log.Printf("staff: listing Super admins for an alert: %v", err)
			return
		}
		ist := time.FixedZone("IST", 5*3600+1800)
		all := append([][2]string{{"When", at.In(ist).Format("2 January 2006, 3:04 PM") + " IST"}}, rows...)
		for _, s := range supers {
			err := mailer.SendStaffNotice(notification.StaffNoticeParams{
				ToEmail:  s.Email,
				Name:     firstName(s.Name),
				Subject:  subject,
				Intro:    intro,
				Rows:     all,
				CTAURL:   strings.TrimRight(cfg.FrontendURL, "/") + path,
				CTALabel: ctaLabel,
				Note:     "If you did not expect this change, check the audit log and undo it.",
			})
			if err != nil {
				log.Printf("staff: sending an alert: %v", err)
			}
		}
	})
}
