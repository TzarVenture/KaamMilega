package push

import (
	"errors"
	"km-backend/internal/common/apperr"
	"log"

	"github.com/gofiber/fiber/v2"
)

type Controller struct {
	service *Service
}

func NewController(service *Service) *Controller {
	return &Controller{service: service}
}

// Register godoc
// @Summary Register this device for push notifications
// @Description Stores the Firebase Cloud Messaging token of the signed-in user's browser or phone. Call it whenever the app starts with push enabled; it is idempotent.
// @Tags push
// @Accept json
// @Produce json
// @Param request body RegisterRequest true "FCM registration token and platform (web, android, ios)"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Router /api/push/tokens [post]
func (ctrl *Controller) Register(c *fiber.Ctx) error {
	userID, _ := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}
	var req RegisterRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if err := ctrl.service.Register(c.UserContext(), userID, req, c.Get(fiber.HeaderUserAgent)); err != nil {
		return fail(c, err)
	}
	return c.JSON(fiber.Map{"registered": true, "push_enabled": ctrl.service.Enabled()})
}

// Unregister godoc
// @Summary Remove this device from push notifications
// @Description Deletes the token when it belongs to the signed-in user (sign-out, or push switched off in this browser).
// @Tags push
// @Accept json
// @Produce json
// @Param request body UnregisterRequest true "FCM registration token"
// @Success 200 {object} map[string]any
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Router /api/push/tokens [delete]
func (ctrl *Controller) Unregister(c *fiber.Ctx) error {
	userID, _ := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}
	var req UnregisterRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if err := ctrl.service.Unregister(c.UserContext(), userID, req); err != nil {
		return fail(c, err)
	}
	return c.JSON(fiber.Map{"unregistered": true})
}

// SendTest godoc
// @Summary Send a test push to my devices
// @Description Sends a real push notification to the signed-in user's own registered browsers and phones (rate limited).
// @Tags push
// @Produce json
// @Success 200 {object} TestResult
// @Failure 429 {object} map[string]any
// @Failure 503 {object} map[string]any
// @Router /api/push/test [post]
func (ctrl *Controller) SendTest(c *fiber.Ctx) error {
	userID, _ := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}
	res, err := ctrl.service.SendTest(c.UserContext(), userID)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(res)
}

func fail(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, ErrPushDisabled):
		return c.Status(fiber.StatusServiceUnavailable).JSON(apperr.Body(err))
	case errors.Is(err, ErrTestTooSoon):
		return c.Status(fiber.StatusTooManyRequests).JSON(apperr.Body(err))
	case errors.Is(err, ErrInvalidToken), errors.Is(err, ErrInvalidPlatform):
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(err))
	case errors.Is(err, ErrUnknownUser):
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	default:
		log.Printf("[push] %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Push notification request failed. Please try again."})
	}
}

// GetPreferences godoc
// @Summary Push notification preferences
// @Description The member's push categories (bookings is always on) and quiet hours (10 pm to 7 am India time, off by default).
// @Tags push
// @Produce json
// @Success 200 {object} PreferencesView
// @Failure 401 {object} map[string]any
// @Router /api/settings/push [get]
func (ctrl *Controller) GetPreferences(c *fiber.Ctx) error {
	userID, _ := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}
	v, err := ctrl.service.GetPreferences(c.UserContext(), userID)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(v)
}

// UpdatePreferences godoc
// @Summary Change push notification preferences
// @Description Changes only the fields sent. Switching every optional category off also turns the old push_notifications setting off (bookings and safety still arrive).
// @Tags push
// @Accept json
// @Produce json
// @Param request body UpdatePreferencesRequest true "job_alerts, chat, promotions, quiet_hours"
// @Success 200 {object} PreferencesView
// @Failure 400 {object} map[string]any
// @Failure 401 {object} map[string]any
// @Router /api/settings/push [put]
func (ctrl *Controller) UpdatePreferences(c *fiber.Ctx) error {
	userID, _ := c.Locals("user_id").(string)
	if userID == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}
	var req UpdatePreferencesRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	v, err := ctrl.service.UpdatePreferences(c.UserContext(), userID, req)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(v)
}
