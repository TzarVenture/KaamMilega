package staff

import (
	"errors"
	"log"
	"time"

	"km-backend/internal/access"
	"km-backend/internal/common/api"
	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
)

// AuthApi serves the staff sign-in and invite join (public), and "who am I" for the admin area.
type AuthApi struct {
	auth *Auth
	repo *Repository
	cfg  *config.Config
}

func NewAuthApi(auth *Auth, repo *Repository, cfg *config.Config) api.Route {
	return &AuthApi{auth: auth, repo: repo, cfg: cfg}
}

const deviceCookie = "km_staff_device"

func (a *AuthApi) Setup(app *fiber.App) {
	app.Post("/api/staff/auth/start", a.start)
	app.Post("/api/staff/auth/verify-sms", a.verifySMS)
	app.Post("/api/staff/auth/verify-email", a.verifyEmail)
	app.Post("/api/staff/auth/logout", a.logout)
	app.Post("/api/staff/join/check", a.checkInvite)
	app.Post("/api/staff/join/start", a.startJoin)
	app.Get("/api/staff/me", access.StaffAuth(), a.me)
}

func client(c *fiber.Ctx) Client {
	return Client{IP: middleware.ClientIP(c), UserAgent: c.Get(fiber.HeaderUserAgent), Device: c.Cookies(deviceCookie)}
}

// start godoc
// @Summary      Staff sign-in, step 1: send the SMS code
// @Description  Sends a code only to active staff, but always answers the same way.
// @Tags         Staff
// @Accept       json
// @Produce      json
// @Param        body  body  map[string]string  true  "{mobile}"
// @Success      200  {object}  map[string]interface{}
// @Router       /api/staff/auth/start [post]
func (a *AuthApi) start(c *fiber.Ctx) error {
	var req struct {
		Mobile string `json:"mobile"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}
	id, err := a.auth.Start(c.UserContext(), req.Mobile)
	if err != nil {
		return respond(c, err)
	}
	return c.JSON(fiber.Map{"challenge_id": id})
}

// verifySMS godoc
// @Summary      Staff sign-in, step 2: check the SMS code
// @Description  Sends the email code (step "email"). A staff member with no email signs in here while the login-required switch is off (step "done").
// @Tags         Staff
// @Accept       json
// @Produce      json
// @Param        body  body  map[string]string  true  "{challenge_id, code}"
// @Success      200  {object}  Result
// @Router       /api/staff/auth/verify-sms [post]
func (a *AuthApi) verifySMS(c *fiber.Ctx) error {
	var req struct {
		ChallengeID string `json:"challenge_id"`
		Code        string `json:"code"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}
	res, err := a.auth.VerifySMS(c.UserContext(), req.ChallengeID, req.Code, client(c))
	if err != nil {
		return respond(c, err)
	}
	a.setCookies(c, res)
	return c.JSON(res)
}

// verifyEmail godoc
// @Summary      Staff sign-in, step 3: check the email code
// @Description  Signs in (staff session cookie plus the ordinary sign-in). For an invite, adds the person to the team first.
// @Tags         Staff
// @Accept       json
// @Produce      json
// @Param        body  body  map[string]string  true  "{challenge_id, code}"
// @Success      200  {object}  Result
// @Router       /api/staff/auth/verify-email [post]
func (a *AuthApi) verifyEmail(c *fiber.Ctx) error {
	var req struct {
		ChallengeID string `json:"challenge_id"`
		Code        string `json:"code"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}
	res, err := a.auth.VerifyEmail(c.UserContext(), req.ChallengeID, req.Code, client(c))
	if err != nil {
		return respond(c, err)
	}
	a.setCookies(c, res)
	return c.JSON(res)
}

// logout godoc
// @Summary      Staff sign-out
// @Description  Ends the staff session and clears the sign-in cookies.
// @Tags         Staff
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Router       /api/staff/auth/logout [post]
func (a *AuthApi) logout(c *fiber.Ctx) error {
	a.auth.Logout(c.UserContext(), c.Cookies(access.StaffCookie), client(c))
	a.clearCookies(c)
	return c.JSON(fiber.Map{"message": "Signed out"})
}

// checkInvite godoc
// @Summary      Check an invite link
// @Tags         Staff
// @Accept       json
// @Produce      json
// @Param        body  body  map[string]string  true  "{token}"
// @Success      200  {object}  JoinInfo
// @Router       /api/staff/join/check [post]
func (a *AuthApi) checkInvite(c *fiber.Ctx) error {
	var req struct {
		Token string `json:"token"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}
	info, err := a.auth.CheckInvite(c.UserContext(), req.Token)
	if err != nil {
		return respond(c, err)
	}
	return c.JSON(info)
}

// startJoin godoc
// @Summary      Join from an invite, step 1: send the SMS code
// @Tags         Staff
// @Accept       json
// @Produce      json
// @Param        body  body  map[string]string  true  "{token, mobile}"
// @Success      200  {object}  map[string]interface{}
// @Router       /api/staff/join/start [post]
func (a *AuthApi) startJoin(c *fiber.Ctx) error {
	var req struct {
		Token  string `json:"token"`
		Mobile string `json:"mobile"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}
	id, err := a.auth.StartJoin(c.UserContext(), req.Token, req.Mobile)
	if err != nil {
		return respond(c, err)
	}
	return c.JSON(fiber.Map{"challenge_id": id})
}

// me godoc
// @Summary      Who am I in the admin area
// @Description  The signed-in staff member, their role and permissions, and the staff session. Needs the staff sign-in. Writes no audit row.
// @Tags         Staff
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Router       /api/staff/me [get]
func (a *AuthApi) me(c *fiber.Ctx) error {
	sess := access.CurrentStaffSession(c)
	ctx := c.UserContext()
	g, err := a.repo.Grant(ctx, sess.UserID)
	if errors.Is(err, access.ErrNotStaff) {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Access denied"})
	}
	if err != nil {
		log.Printf("staff: loading a grant: %v", err)
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "Please try again in a moment"})
	}
	m, err := a.repo.MemberByID(ctx, g.StaffID)
	if err != nil || m == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "Please try again in a moment"})
	}
	perms := g.Perms
	if g.RoleKey == access.RoleSuperAdmin {
		perms = access.All
	}
	required, _ := a.repo.LoginRequired(ctx)
	out := fiber.Map{
		"staff":          fiber.Map{"id": m.ID, "name": m.Name, "email": m.Email, "role_key": m.RoleKey, "role_name": m.RoleName},
		"permissions":    perms,
		"session":        nil,
		"login_required": required,
		"idle_limit_sec": int(access.StaffIdleLimit.Seconds()),
	}
	if info, err := a.repo.SessionByID(ctx, sess.ID); err == nil && info != nil {
		out["session"] = fiber.Map{"id": info.ID, "created_at": info.CreatedAt, "expires_at": info.ExpiresAt,
			"last_seen_at": info.LastSeenAt, "single_factor": info.SingleFactor}
	}
	return c.JSON(out)
}

func respond(c *fiber.Ctx, err error) error {
	if apperr.CodeOf(err) == "" {
		log.Printf("staff sign-in: %v", err)
	}
	return apperr.Respond(c, err)
}

func (a *AuthApi) secure(c *fiber.Ctx) bool {
	return a.cfg.Environment == "production" || c.Protocol() == "https"
}

// setCookies signs the browser in to the admin area after a finished step: the staff cookie and
// the device cookie. The member sign-in cookies are never set or touched here: a staff member who
// is also a member signs in to the website separately.
func (a *AuthApi) setCookies(c *fiber.Ctx, res *Result) {
	if res.Step != "done" || res.staffToken == "" {
		return
	}
	secure := a.secure(c)
	c.Cookie(&fiber.Cookie{Name: access.StaffCookie, Value: res.staffToken, Path: "/api", Expires: res.expires,
		MaxAge: int(time.Until(res.expires).Seconds()), HTTPOnly: true, Secure: secure, SameSite: "Strict"})
	const year = 365 * 24 * time.Hour
	c.Cookie(&fiber.Cookie{Name: deviceCookie, Value: res.device, Path: "/api/staff/auth", Expires: time.Now().Add(year),
		MaxAge: int(year.Seconds()), HTTPOnly: true, Secure: secure, SameSite: "Strict"})
}

func (a *AuthApi) clearCookies(c *fiber.Ctx) {
	secure := a.secure(c)
	past := time.Now().Add(-24 * time.Hour)
	for _, ck := range []fiber.Cookie{
		{Name: access.StaffCookie, Path: "/api", HTTPOnly: true, SameSite: "Strict"},
	} {
		ck.Expires, ck.MaxAge, ck.Secure = past, -1, secure
		c.Cookie(&ck)
	}
}
