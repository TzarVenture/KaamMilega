package user

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"km-backend/internal/access"
	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/features/analytics"

	"github.com/gofiber/fiber/v2"
	"km-backend/internal/middleware"
)

type UserController struct {
	service UserService
	config  *config.Config
}

// Fields a user may not set on their own profile via PATCH /api/user/profile
var selfUpdateBlockedFields = []string{"roles", "verification_status", "is_email_verified"}

func NewUserController(service UserService, cfg *config.Config) *UserController {
	return &UserController{service: service, config: cfg}
}

// hasRole reports whether the authenticated request carries the given role claim
func hasRole(c *fiber.Ctx, role string) bool {
	switch roles := c.Locals("roles").(type) {
	case []interface{}:
		for _, r := range roles {
			if s, ok := r.(string); ok && s == role {
				return true
			}
		}
	case []string:
		for _, r := range roles {
			if r == role {
				return true
			}
		}
	}
	return false
}

// setAuthCookies issues HttpOnly session token and readable role cookie
func (ctrl *UserController) setAuthCookies(c *fiber.Ctx, token string, user *User, preferredRole string) {
	if token == "" || user == nil {
		return
	}

	// The portal cookie names a role the person really holds: someone still setting up a
	// company is not a recruiter yet
	primaryRole := RoleUser
	if preferredRole != "" && slices.Contains(user.Roles, preferredRole) {
		primaryRole = preferredRole
	} else if len(user.Roles) > 0 && user.Roles[0] != "" {
		primaryRole = user.Roles[0]
	}

	// In production or HTTPS, mark cookies as secure
	isSecure := ctrl.config.Environment == "production" || c.Protocol() == "https"
	expires := time.Now().Add(middleware.SessionTTL)
	maxAge := int(middleware.SessionTTL.Seconds())

	// 1. Primary Auth Token (HttpOnly, inaccessible via client JS, immune to XSS)
	c.Cookie(&fiber.Cookie{
		Name:     "km_auth_token",
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   maxAge,
		HTTPOnly: true,
		Secure:   isSecure,
		SameSite: "Lax",
	})

	// 2. User Role (Readable by Next.js Edge Middleware for 0ms server-side routing)
	c.Cookie(&fiber.Cookie{
		Name:     "km_user_role",
		Value:    primaryRole,
		Path:     "/",
		Expires:  expires,
		MaxAge:   maxAge,
		HTTPOnly: false,
		Secure:   isSecure,
		SameSite: "Lax",
	})
}

// clearAuthCookies removes auth cookies from the browser
func (ctrl *UserController) clearAuthCookies(c *fiber.Ctx) {
	isSecure := ctrl.config.Environment == "production" || c.Protocol() == "https"

	c.Cookie(&fiber.Cookie{
		Name:     "km_auth_token",
		Value:    "",
		Path:     "/",
		Expires:  time.Now().Add(-24 * time.Hour),
		MaxAge:   -1,
		HTTPOnly: true,
		Secure:   isSecure,
		SameSite: "Lax",
	})

	c.Cookie(&fiber.Cookie{
		Name:     "km_user_role",
		Value:    "",
		Path:     "/",
		Expires:  time.Now().Add(-24 * time.Hour),
		MaxAge:   -1,
		HTTPOnly: false,
		Secure:   isSecure,
		SameSite: "Lax",
	})
}

// Logout godoc
// @Summary User Logout
// @Description Clear authentication cookies
// @Tags auth
// @Success 200 {object} map[string]string
// @Router /api/auth/logout [post]
func (ctrl *UserController) Logout(c *fiber.Ctx) error {
	ctrl.clearAuthCookies(c)
	return c.JSON(fiber.Map{
		"message": "Logged out successfully",
	})
}

// SendOTP godoc
// @Summary Send OTP
// @Description Send OTP to mobile
// @Tags auth
// @Accept json
// @Produce json
// @Param request body SendOTPRequest true "Mobile Number"
// @Success 200 {object} map[string]string
// @Router /api/auth/otp/send [post]
func (ctrl *UserController) SendOTP(c *fiber.Ctx) error {
	var req SendOTPRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}

	role := req.Role
	if role == "" {
		role = RoleUser
	}

	if err := ctrl.service.SendOTP(c.Context(), req.Mobile, role); err != nil {
		log.Printf("SendOTP Error: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}

	return c.JSON(fiber.Map{"message": "OTP sent successfully"})
}

// VerifyOTP godoc
// @Summary Verify OTP
// @Description Verify OTP and login/register
// @Tags auth
// @Accept json
// @Produce json
// @Param request body VerifyOTPRequest true "Mobile and Code"
// @Success 200 {object} VerifyOTPResponse
// @Router /api/auth/otp/verify [post]
func (ctrl *UserController) VerifyOTP(c *fiber.Ctx) error {
	var req VerifyOTPRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}

	role := req.Role
	if role == "" {
		role = RoleUser
	}

	res, err := ctrl.service.VerifyOTP(c.Context(), req.Mobile, req.Code, role)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}

	ctrl.setAuthCookies(c, res.Token, res.User, role)
	return c.JSON(res)
}

// Register godoc
// @Summary Register User
// @Description Complete registration
// @Tags auth
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body RegisterRequest true "Profile Details"
// @Success 200 {object} User
// @Router /api/auth/register [post]
func (ctrl *UserController) Register(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	var req RegisterRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}

	user, err := ctrl.service.Register(c.Context(), userID, req)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}

	// Sign-up can add a role (a finished company form makes a recruiter): issue a token and
	// portal cookie that carry it
	portal := c.Cookies("km_user_role")
	if slices.Contains(req.Roles, RoleRecruiter) {
		portal = RoleRecruiter
	}
	if token, err := ctrl.service.GenerateToken(user); err == nil {
		ctrl.setAuthCookies(c, token, user, portal)
	}
	return c.JSON(user)
}

// GetProfile godoc
// @Summary Get User Profile
// @Description Get current user profile
// @Tags auth
// @Security BearerAuth
// @Accept json
// @Produce json
// @Success 200 {object} User
// @Router /api/user/profile [get]
func (ctrl *UserController) GetProfile(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		ctrl.clearAuthCookies(c)
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "User not found"})
	}

	user, err := ctrl.service.GetProfile(c.Context(), userID)
	if err != nil {
		if err.Error() == "user not found" {
			ctrl.clearAuthCookies(c)
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "User not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	user.Badges = BadgesOf(user, time.Now())
	return c.JSON(user)
}

func (ctrl *UserController) GetProfileCompletion(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		ctrl.clearAuthCookies(c)
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	completion, err := ctrl.service.GetProfileCompletion(c.Context(), userID)
	if err != nil {
		if err.Error() == "user not found" {
			ctrl.clearAuthCookies(c)
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "User not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(completion)
}

// GetOtherUserProfile godoc
// @Summary Get Other User Profile
// @Description Get other user profile by ID. Enforces profile_visibility settings.
// @Tags user
// @Accept json
// @Produce json
// @Param id path string true "User ID"
// @Success 200 {object} User
// @Router /api/user/{id} [get]
func (ctrl *UserController) GetOtherUserProfile(c *fiber.Ctx) error {
	targetUserID := c.Params("id")
	if targetUserID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "User ID is required"})
	}

	// Determine who is requesting
	requesterID, _ := c.Locals("user_id").(string)

	user, err := ctrl.service.GetProfile(c.Context(), targetUserID)
	if err != nil {
		if err.Error() == "user not found" {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "User not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	// Account status and profile_visibility decide who may see this profile; owners always can
	targetIDHex := user.ID.Hex()
	if requesterID != targetIDHex {
		allowed, err := ctrl.service.CanViewProfile(c.Context(), user, requesterID, hasRole(c, RoleAdmin))
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Could not load this profile"})
		}
		if !allowed {
			if !IsActiveAccount(user.AccountStatus) {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "This account is not available", "visible": false})
			}
			msg := "This profile is private"
			if user.Settings.ProfileVisibility == "connections" {
				msg = "This profile is visible to connections only"
			}
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": msg, "visible": false})
		}
		// Contact details and other owner-only fields never reach other members; admins see everything
		if !hasRole(c, RoleAdmin) {
			user = user.PublicView()
		}
		user.HasPassword = false
	}

	return c.JSON(user)
}

// RecordProfileView godoc
// @Summary Count a profile view
// @Description Sent by the profile page once someone else's profile has loaded. Each member counts once a day per profile, shown the way they chose in settings (name, characteristics or private). Loading a member's details elsewhere (chat, lists) is not a view, and admins are never counted.
// @Tags user
// @Param id path string true "The viewed member's ID"
// @Success 204
// @Router /api/user/{id}/view [post]
func (ctrl *UserController) RecordProfileView(c *fiber.Ctx) error {
	if hasRole(c, RoleAdmin) {
		return c.SendStatus(fiber.StatusNoContent)
	}
	viewerID, _ := c.Locals("user_id").(string)
	err := ctrl.service.RecordProfileView(c.Context(), c.Params("id"), viewerID)
	if errors.Is(err, ErrViewedProfileNotFound) {
		return c.Status(fiber.StatusNotFound).JSON(apperr.Body(err))
	}
	if err != nil {
		log.Printf("analytics: recording a profile view: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// GetAnalytics godoc
// @Summary Your profile analytics
// @Description Profile viewers (different people), post impressions and search appearances for the last 7, 28 or 90 days, each with the previous period and a daily series, plus the latest people who viewed the profile in the past 90 days. Each person counts once a day.
// @Tags user
// @Produce json
// @Param days query int false "7 | 28 | 90 (default 28)"
// @Success 200 {object} AnalyticsResponse
// @Router /api/user/analytics [get]
func (ctrl *UserController) GetAnalytics(c *fiber.Ctx) error {
	userID, _ := c.Locals("user_id").(string)
	res, err := ctrl.service.GetAnalytics(c.Context(), userID, c.QueryInt("days", 28))
	if errors.Is(err, analytics.ErrInvalidRange) {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}
	if err != nil {
		log.Printf("analytics summary for %s: %v", userID, err)
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	return c.JSON(res)
}

func (ctrl *UserController) AddEducation(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	var edu Education
	if err := c.BodyParser(&edu); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}

	user, err := ctrl.service.AddEducation(c.Context(), userID, edu)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(user)
}

func (ctrl *UserController) UpdateEducation(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	eduID := c.Params("id")
	if eduID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Education ID is required"})
	}

	var edu Education
	if err := c.BodyParser(&edu); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}

	user, err := ctrl.service.UpdateEducation(c.Context(), userID, eduID, edu)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}

	return c.JSON(user)
}

func (ctrl *UserController) DeleteEducation(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	eduID := c.Params("id")
	if eduID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Education ID is required"})
	}

	user, err := ctrl.service.DeleteEducation(c.Context(), userID, eduID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(user)
}

func (ctrl *UserController) AddExperience(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	var exp Experience
	if err := c.BodyParser(&exp); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}

	user, err := ctrl.service.AddExperience(c.Context(), userID, exp)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(user)
}

func (ctrl *UserController) UpdateExperience(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	expID := c.Params("id")
	if expID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Experience ID is required"})
	}

	var exp Experience
	if err := c.BodyParser(&exp); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}

	user, err := ctrl.service.UpdateExperience(c.Context(), userID, expID, exp)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}

	return c.JSON(user)
}

func (ctrl *UserController) DeleteExperience(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	expID := c.Params("id")
	if expID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Experience ID is required"})
	}

	user, err := ctrl.service.DeleteExperience(c.Context(), userID, expID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(user)
}

func (ctrl *UserController) AddProject(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	var project Project
	if err := c.BodyParser(&project); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	user, err := ctrl.service.AddProject(c.Context(), userID, project)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}

	return c.JSON(user)
}

func (ctrl *UserController) UpdateProject(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	projectID := c.Params("id")
	if projectID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Project ID is required"})
	}

	var project Project
	if err := c.BodyParser(&project); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	user, err := ctrl.service.UpdateProject(c.Context(), userID, projectID, project)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}

	return c.JSON(user)
}

func (ctrl *UserController) DeleteProject(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	projectID := c.Params("id")
	if projectID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Project ID is required"})
	}

	user, err := ctrl.service.DeleteProject(c.Context(), userID, projectID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(user)
}

func (ctrl *UserController) AddSkill(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	var req struct {
		SkillName string `json:"skill_name"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}

	user, err := ctrl.service.AddSkill(c.Context(), userID, req.SkillName)
	if errors.Is(err, ErrSkillNotInCatalogue) || errors.Is(err, ErrSkillRequired) {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(user)
}

func (ctrl *UserController) DeleteSkill(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	skillName := c.Params("skillName")
	if skillName == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Skill name is required"})
	}

	user, err := ctrl.service.DeleteSkill(c.Context(), userID, skillName)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(user)
}

func (ctrl *UserController) UpdateProfile(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	var updates map[string]interface{}
	if err := c.BodyParser(&updates); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}

	// Privileged fields can only be changed by admins or verified server-side flows
	// (email verification happens in VerifyEmailOTP).
	for _, key := range selfUpdateBlockedFields {
		delete(updates, key)
	}

	user, err := ctrl.service.UpdateProfile(c.Context(), userID, updates)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(user)
}

func (ctrl *UserController) UpdateLocation(c *fiber.Ctx) error {
	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	var req struct {
		Lat float64 `json:"lat"`
		Lng float64 `json:"lng"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	updates := map[string]interface{}{
		"last_login_lat": req.Lat,
		"last_login_lng": req.Lng,
	}

	_, err := ctrl.service.UpdateProfile(c.Context(), userID, updates)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(fiber.Map{"message": "Location updated successfully"})
}

func (ctrl *UserController) SendEmailOTP(c *fiber.Ctx) error {
	var req SendEmailOTPRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}

	if err := ctrl.service.SendEmailOTP(c.Context(), req.Email); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(fiber.Map{"message": "OTP sent to email successfully"})
}

func (ctrl *UserController) VerifyEmailOTP(c *fiber.Ctx) error {
	var req VerifyEmailOTPRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}

	userID, _ := c.Locals("user_id").(string)
	if userID == "" {
		// Public route: identify a signed-in user from the bearer header or the HttpOnly session cookie
		tokenString := strings.TrimPrefix(c.Get("Authorization"), "Bearer ")
		if tokenString == "" {
			tokenString = c.Cookies("km_auth_token")
		}
		if tokenString != "" {
			// A revoked or inactive session counts as signed out
			if sub, err := middleware.VerifyToken(c.Context(), tokenString, ctrl.config.JWTSecret); err == nil {
				userID = sub
			}
		}
	}

	if err := ctrl.service.VerifyEmailOTP(c.Context(), req.Email, req.Code, userID); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}

	return c.JSON(fiber.Map{"message": "Email verified successfully"})
}

// GetAllUsers godoc
// @Summary Get All Users
// @Description Get all users (Admin only)
// @Tags user
// @Accept json
// @Produce json
// @Success 200 {array} User
// @Router /api/admin/users [get]
func (ctrl *UserController) GetAllUsers(c *fiber.Ctx) error {
	// Add role check here if needed, or rely on middleware
	// userID := c.Locals("user_id").(string)

	users, err := ctrl.service.GetAllUsers(c.Context())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(users)
}

func (ctrl *UserController) GetExperts(c *fiber.Ctx) error {
	users, err := ctrl.service.GetExperts(c.Context())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	// Public route: no contact details
	return c.JSON(PublicViews(users))
}

func (ctrl *UserController) GetCommunityUsers(c *fiber.Ctx) error {
	users, err := ctrl.service.GetCommunityUsers(c.Context())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	// Public route: no contact details
	return c.JSON(PublicViews(users))
}

func (ctrl *UserController) GetPlatformStats(c *fiber.Ctx) error {
	stats, err := ctrl.service.GetPlatformStats(c.Context())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	return c.JSON(fiber.Map{"success": true, "stats": stats})
}

func (ctrl *UserController) GetPlatformLiveActivity(c *fiber.Ctx) error {
	activity, err := ctrl.service.GetLiveActivity(c.Context())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	return c.JSON(fiber.Map{"success": true, "events": activity})
}

func (ctrl *UserController) SearchUsers(c *fiber.Ctx) error {
	query := c.Query("q")
	searcherID, _ := c.Locals("user_id").(string)
	// Admins looking people up don't count as search appearances
	if hasRole(c, RoleAdmin) {
		searcherID = ""
	}
	users, err := ctrl.service.SearchUsers(c.Context(), searcherID, query)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	// Return basic info only
	return c.JSON(PublicViews(users))
}

func (ctrl *UserController) ApplyForExpert(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	var req ApplyExpertRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}

	user, err := ctrl.service.ApplyForExpert(c.Context(), userID, req)
	if err != nil {
		return c.Status(validationStatus(err)).JSON(apperr.Body(err))
	}
	access.Notify(access.Alert{Kind: "expert.applied", Permission: access.ExpertsApprove, Title: "New Expert application",
		Body: "A member applied to become an Expert.", Link: "/admin/expert-requests", TargetType: "user", TargetID: userID})

	return c.JSON(user)
}

// GetExpertApplication returns the user's Expert application state for the apply page
func (ctrl *UserController) GetExpertApplication(c *fiber.Ctx) error {
	userID, _ := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}
	status, err := ctrl.service.GetExpertApplication(c.Context(), userID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	return c.JSON(status)
}

func (ctrl *UserController) ApproveExpert(c *fiber.Ctx) error {
	targetUserID := c.Params("id")
	if targetUserID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "User ID is required"})
	}

	var req ApproveExpertRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request"})
	}

	// The admin group's middleware already checked the admin role
	adminID, _ := c.Locals("user_id").(string)

	user, err := ctrl.service.ApproveExpert(c.Context(), adminID, targetUserID, req)
	if err != nil {
		return c.Status(validationStatus(err)).JSON(apperr.Body(err))
	}

	return c.JSON(user)
}

func (ctrl *UserController) GetExpertRequests(c *fiber.Ctx) error {
	users, err := ctrl.service.GetExpertRequests(c.Context())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	return c.JSON(users)
}

// LoginWithPassword godoc
// @Summary Login with Email/Mobile and Password
// @Description Authenticate user via email/mobile and password
// @Tags auth
// @Accept json
// @Produce json
// @Param request body PasswordLoginRequest true "Credentials"
// @Success 200 {object} PasswordLoginResponse
// @Router /api/auth/login/password [post]
func (ctrl *UserController) LoginWithPassword(c *fiber.Ctx) error {
	var req PasswordLoginRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request format"})
	}

	res, err := ctrl.service.LoginWithPassword(c.Context(), req)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}

	if res.RequiresPasswordSetup {
		return c.Status(fiber.StatusOK).JSON(res)
	}

	ctrl.setAuthCookies(c, res.Token, res.User, "")
	return c.JSON(res)
}

// SetPassword godoc
// @Summary Set or Change Password
// @Description Set or update user password
// @Tags user
// @Accept json
// @Produce json
// @Param request body SetPasswordRequest true "Password details"
// @Success 200 {object} map[string]string
// @Router /api/user/password [put]
func (ctrl *UserController) SetPassword(c *fiber.Ctx) error {
	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	var req SetPasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request format"})
	}

	if err := ctrl.service.SetPassword(c.Context(), userID, req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}

	// Other devices were signed out; keep this one signed in with a fresh token
	// The token travels only in the HttpOnly cookie; it is never handed to page scripts
	if _, err := ctrl.reissueSession(c, userID); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Password updated. Please sign in again."})
	}
	return c.JSON(fiber.Map{"message": "Password updated. Other devices have been signed out."})
}

// RevokeOtherSessions godoc
// @Summary Sign out of all other devices
// @Tags User
// @Security BearerAuth
// @Success 200 {object} map[string]string
// @Router /user/sessions/revoke-others [post]
func (ctrl *UserController) RevokeOtherSessions(c *fiber.Ctx) error {
	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}
	if err := ctrl.service.RevokeSessions(c.Context(), userID); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Could not sign out other devices"})
	}
	if _, err := ctrl.reissueSession(c, userID); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Signed out everywhere. Please sign in again."})
	}
	return c.JSON(fiber.Map{"message": "Signed out of all other devices"})
}

// reissueSession issues a token for the current session version and refreshes the auth cookies
func (ctrl *UserController) reissueSession(c *fiber.Ctx, userID string) (string, error) {
	user, err := ctrl.service.GetProfile(c.Context(), userID)
	if err != nil {
		return "", err
	}
	token, err := ctrl.service.GenerateToken(user)
	if err != nil {
		return "", err
	}
	ctrl.setAuthCookies(c, token, user, c.Cookies("km_user_role"))
	return token, nil
}

func (ctrl *UserController) ForgotPassword(c *fiber.Ctx) error {
	var req ForgotPasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	if err := ctrl.service.ForgotPassword(c.Context(), req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}

	return c.JSON(fiber.Map{"message": "Password reset code sent to your email"})
}

func (ctrl *UserController) ResetPassword(c *fiber.Ctx) error {
	var req ResetPasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	if err := ctrl.service.ResetPassword(c.Context(), req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}

	return c.JSON(fiber.Map{"message": "Password reset successfully. You can now sign in with your new password."})
}

func (ctrl *UserController) UpdateUserRoles(c *fiber.Ctx) error {
	targetUserID := c.Params("id")
	if targetUserID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "User ID is required"})
	}

	var req struct {
		Roles []string `json:"roles"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if self, _ := c.Locals("user_id").(string); self == targetUserID {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "You can't change your own roles"})
	}

	current, err := ctrl.service.GetProfile(c.Context(), targetUserID)
	if err != nil && err.Error() != "user not found" {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	if current == nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "User not found"})
	}
	roles, err := nextRoles(current.Roles, req.Roles)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	user, err := ctrl.service.UpdateProfile(c.Context(), targetUserID, map[string]interface{}{"roles": roles})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	if user == nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "User not found"})
	}
	access.Record(c, "user.roles_change", "user", targetUserID, current.Roles, roles, "")

	return c.JSON(user)
}

// assignableRoles are the only roles an admin can set on a user. Admin (staff) access is given
// through the staff team, never here.
var assignableRoles = []string{RoleUser, RoleRecruiter, RoleExpert}

// adminProfileUpdates is what an admin's profile edit may change: everything UpdateProfile
// accepts except roles, which only PATCH /admin/users/:id/roles changes (roles.manage, audited).
func adminProfileUpdates(req map[string]interface{}) map[string]interface{} {
	delete(req, "roles")
	return req
}

// canEditProfile: a team member's (admin's) profile holds the mobile and email they sign in
// with, so changing it could take over their access. Only someone who manages roles may edit it.
func canEditProfile(targetRoles []string, g access.Grant) bool {
	return !slices.Contains(targetRoles, RoleAdmin) || g.Has(access.RolesManage)
}

// errAdminRoleLocked: admin (staff) access is given and taken away by the staff team, not here.
var errAdminRoleLocked = errors.New("Admin access can't be added or removed here")

// nextRoles is the roles a user ends up with when an admin asks for requested. "admin" may appear
// only if the user already has it (the admin page sends the full list back), so this endpoint can
// neither create an admin nor lock one out.
func nextRoles(current, requested []string) ([]string, error) {
	isAdmin := slices.Contains(current, RoleAdmin)
	var out []string
	for _, r := range requested {
		switch {
		case r == RoleAdmin && !isAdmin:
			return nil, errAdminRoleLocked
		case r != RoleAdmin && !slices.Contains(assignableRoles, r):
			return nil, fmt.Errorf("Role %q can't be set here; allowed roles are user, recruiter and expert", r)
		}
		if !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	if isAdmin && !slices.Contains(out, RoleAdmin) {
		return nil, errAdminRoleLocked
	}
	return out, nil
}

func (ctrl *UserController) AdminUpdateUserProfile(c *fiber.Ctx) error {
	targetUserID := c.Params("id")
	if targetUserID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "User ID is required"})
	}

	var req map[string]interface{}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	target, err := ctrl.service.GetProfile(c.Context(), targetUserID)
	if err != nil && err.Error() != "user not found" {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	if target == nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "User not found"})
	}
	if g, _ := access.CurrentGrant(c); !canEditProfile(target.Roles, g) {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Only a Super admin can edit a team member's profile"})
	}

	user, err := ctrl.service.UpdateProfile(c.Context(), targetUserID, adminProfileUpdates(req))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	if user == nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "User not found"})
	}

	return c.JSON(user)
}

func (ctrl *UserController) ToggleBookmark(c *fiber.Ctx) error {
	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	jobID := c.Params("jobId")
	if jobID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "jobId parameter is required"})
	}

	bookmarks, err := ctrl.service.ToggleBookmark(c.Context(), userID, jobID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(fiber.Map{
		"message":         "Bookmark updated",
		"bookmarked_jobs": bookmarks,
	})
}

func (ctrl *UserController) GetBookmarkedJobs(c *fiber.Ctx) error {
	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	user, err := ctrl.service.GetProfile(c.Context(), userID)
	if err != nil || user == nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "User not found"})
	}

	return c.JSON(fiber.Map{
		"bookmarked_jobs": user.BookmarkedJobs,
	})
}

func (ctrl *UserController) GetSettings(c *fiber.Ctx) error {
	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	settings, err := ctrl.service.GetUserSettings(c.Context(), userID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(settings)
}

func (ctrl *UserController) UpdateSettings(c *fiber.Ctx) error {
	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	var req UserSettings
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid settings payload"})
	}

	updated, err := ctrl.service.UpdateUserSettings(c.Context(), userID, req)
	if errors.Is(err, ErrInvalidProfileViewing) {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(fiber.Map{
		"message":  "Settings updated successfully",
		"settings": updated,
	})
}

func (ctrl *UserController) UpdateUsername(c *fiber.Ctx) error {
	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	var req UpdateUsernameRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request payload"})
	}

	updated, err := ctrl.service.UpdateUsername(c.Context(), userID, req.Username)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}

	return c.JSON(fiber.Map{
		"message":  "Custom URL updated successfully",
		"username": updated.Username,
		"user":     updated,
	})
}

func (ctrl *UserController) CheckUsernameAvailability(c *fiber.Ctx) error {
	username := c.Query("username")
	currentUserID, _ := c.Locals("user_id").(string)

	available, message, err := ctrl.service.CheckUsernameAvailability(c.Context(), currentUserID, username)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}

	return c.JSON(fiber.Map{
		"available": available,
		"message":   message,
		"username":  strings.ToLower(strings.TrimSpace(username)),
	})
}

func (ctrl *UserController) UpdateOpenToWork(c *fiber.Ctx) error {
	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	var req OpenToWorkPreferences
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request payload"})
	}

	updated, err := ctrl.service.UpdateOpenToWork(c.Context(), userID, req)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}

	return c.JSON(fiber.Map{
		"message":      "Open to work preferences updated",
		"open_to_work": updated.OpenToWork,
		"user":         updated,
	})
}

func (ctrl *UserController) UpdateProvidingServices(c *fiber.Ctx) error {
	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	var req ProvidingServicesPreferences
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request payload"})
	}

	updated, err := ctrl.service.UpdateProvidingServices(c.Context(), userID, req)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	}

	return c.JSON(fiber.Map{
		"message":            "Providing services preferences updated",
		"providing_services": updated.ProvidingServices,
		"user":               updated,
	})
}

func (ctrl *UserController) ExportUsersCSV(c *fiber.Ctx) error {
	role := c.Query("role")
	data, err := ctrl.service.ExportUsersCSV(c.Context(), role)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to generate users export: " + err.Error(),
		})
	}

	filename := fmt.Sprintf("km_users_%s.csv", time.Now().Format("20060102_150405"))
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	return c.Send(data)
}

func (ctrl *UserController) ExportJobsCSV(c *fiber.Ctx) error {
	status := c.Query("status")
	data, err := ctrl.service.ExportJobsCSV(c.Context(), status)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to generate jobs export: " + err.Error(),
		})
	}

	filename := fmt.Sprintf("km_jobs_%s.csv", time.Now().Format("20060102_150405"))
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	return c.Send(data)
}

func (ctrl *UserController) ExportRevenueCSV(c *fiber.Ctx) error {
	status := c.Query("status")
	data, err := ctrl.service.ExportRevenueCSV(c.Context(), status)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to generate revenue export: " + err.Error(),
		})
	}

	filename := fmt.Sprintf("km_revenue_%s.csv", time.Now().Format("20060102_150405"))
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	return c.Send(data)
}

func (ctrl *UserController) GlobalSearch(c *fiber.Ctx) error {
	query := c.Query("q")
	res, err := ctrl.service.GlobalSearch(c.Context(), query)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to perform global search: " + err.Error(),
		})
	}
	return c.JSON(res)
}
