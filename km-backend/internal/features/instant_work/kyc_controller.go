package instant_work

import (
	"strconv"

	"km-backend/internal/access"
	common_api "km-backend/internal/common/api"
	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// KYCController serves worker KYC: the worker's own endpoints and the staff review queue
type KYCController struct {
	kyc     *KYCService
	service InstantWorkService
}

func NewKYCController(kyc *KYCService, service InstantWorkService) *KYCController {
	return &KYCController{kyc: kyc, service: service}
}

// KYCApi registers the KYC routes
type KYCApi struct {
	ctrl   *KYCController
	config *config.Config
}

func NewKYCApi(ctrl *KYCController, cfg *config.Config) common_api.Route {
	return &KYCApi{ctrl: ctrl, config: cfg}
}

func (api *KYCApi) Setup(app *fiber.App) {
	jwtAuth := middleware.AuthMiddleware(api.config.JWTSecret)

	// Per route, not a group: a group would add jwtAuth to every /api/instant-work route a second time
	app.Get("/api/instant-work/eligibility", jwtAuth, api.ctrl.Eligibility)
	app.Get("/api/instant-work/kyc", jwtAuth, api.ctrl.MyKYC)
	app.Post("/api/instant-work/kyc", jwtAuth, api.ctrl.SubmitKYC)

	admin := app.Group("/api/admin/instant-kyc", access.StaffAuth())
	admin.Get("/", access.RequirePermission(access.WorkersVerify), api.ctrl.Queue)
	admin.Get("/:userId", access.RequirePermission(access.WorkersVerify), api.ctrl.Detail)
	admin.Put("/:userId/decision", access.RequirePermission(access.WorkersVerify), api.ctrl.Decide)
	app.Put("/api/admin/instant-services/:code/kyc-level", access.StaffAuth(), access.RequirePermission(access.CatalogManage), api.ctrl.SetServiceLevel)
}

// Eligibility godoc
// @Summary Can the worker go online for a service
// @Description Every reason the worker can't go online or accept kaam in the service, with machine codes and plain messages. can_go_online is true when no reason blocks.
// @Tags instant-work
// @Produce json
// @Param skill query string true "Service code"
// @Success 200 {object} Eligibility
// @Router /api/instant-work/eligibility [get]
func (ctrl *KYCController) Eligibility(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	el, err := ctrl.service.WorkerEligibility(c.UserContext(), userID, c.Query("skill"))
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(el)
}

// MyKYC godoc
// @Summary The worker's KYC status
// @Tags instant-work
// @Produce json
// @Success 200 {object} KYCStatusResponse
// @Router /api/instant-work/kyc [get]
func (ctrl *KYCController) MyKYC(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	st, err := ctrl.kyc.Status(c.UserContext(), userID)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(st)
}

// SubmitKYC godoc
// @Summary Send KYC documents
// @Description Upload the photos first through POST /api/files/upload (kind kyc_document for ID and licence photos, kyc_selfie for the selfie), then send their /api/files/{id} references here. Only the last 4 characters of each number are stored.
// @Tags instant-work
// @Accept json
// @Produce json
// @Param body body SubmitKYCRequest true "KYC"
// @Success 201 {object} KYCStatusResponse
// @Router /api/instant-work/kyc [post]
func (ctrl *KYCController) SubmitKYC(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	var req SubmitKYCRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(ErrKYCInvalid))
	}
	st, err := ctrl.kyc.Submit(c.UserContext(), userID, req)
	if err != nil {
		return fail(c, err)
	}
	access.Notify(access.Alert{Kind: "kyc.submitted", Permission: access.WorkersVerify, Title: "New worker ID check",
		Body: "A worker sent their ID and selfie for review.", Link: "/admin/worker-kyc", TargetType: "user", TargetID: userID.Hex()})
	return c.Status(fiber.StatusCreated).JSON(st)
}

// Queue godoc
// @Summary Worker KYC review queue (staff)
// @Tags admin
// @Produce json
// @Param status query string false "pending | under_review | verified | rejected | resubmission_required | expired"
// @Param page query int false "Page, from 1"
// @Param limit query int false "Per page, up to 100"
// @Success 200 {object} KYCQueuePage
// @Router /api/admin/instant-kyc [get]
func (ctrl *KYCController) Queue(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page"))
	limit, _ := strconv.Atoi(c.Query("limit"))
	out, err := ctrl.kyc.Queue(c.UserContext(), c.Query("status"), page, limit)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(out)
}

func workerParam(c *fiber.Ctx) (primitive.ObjectID, error) {
	id, err := primitive.ObjectIDFromHex(c.Params("userId"))
	if err != nil {
		return id, ErrKYCNotFound
	}
	return id, nil
}

// Detail godoc
// @Summary One worker's KYC with 10-minute links to the photos (staff)
// @Description Opening a pending submission moves it to under_review. Viewing is recorded in the audit log.
// @Tags admin
// @Produce json
// @Param userId path string true "Worker user ID"
// @Success 200 {object} KYCDetail
// @Router /api/admin/instant-kyc/{userId} [get]
func (ctrl *KYCController) Detail(c *fiber.Ctx) error {
	staffID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	workerID, err := workerParam(c)
	if err != nil {
		return fail(c, err)
	}
	d, err := ctrl.kyc.Detail(c.UserContext(), staffID, workerID)
	if err != nil {
		return fail(c, err)
	}
	// Opening ID documents is a sensitive view
	access.Record(c, "instant_kyc.view", "user", workerID.Hex(), nil, nil, "")
	c.Set("Cache-Control", "no-store")
	return c.JSON(d)
}

// Decide godoc
// @Summary Approve, reject or ask for resubmission of a worker's KYC (staff)
// @Tags admin
// @Accept json
// @Produce json
// @Param userId path string true "Worker user ID"
// @Param body body KYCDecisionRequest true "Decision"
// @Success 200 {object} KYCRecord
// @Router /api/admin/instant-kyc/{userId}/decision [put]
func (ctrl *KYCController) Decide(c *fiber.Ctx) error {
	staffID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	workerID, err := workerParam(c)
	if err != nil {
		return fail(c, err)
	}
	var req KYCDecisionRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(ErrKYCInvalid))
	}
	before, after, err := ctrl.kyc.Decide(c.UserContext(), staffID, workerID, req)
	if err != nil {
		return fail(c, err)
	}
	access.Record(c, "instant_kyc."+after.Status, "user", workerID.Hex(), auditView(before), auditView(after), after.Reason)
	return c.JSON(after)
}

// auditView keeps file references out of the audit log
func auditView(r *KYCRecord) map[string]any {
	if r == nil {
		return nil
	}
	return map[string]any{"status": r.Status, "id_type": r.IDType, "id_last4": r.IDLast4, "dl_last4": r.DLLast4,
		"expires_at": r.ExpiresAt, "dl_expires_at": r.DLExpiresAt}
}

// SetServiceLevel godoc
// @Summary Set the KYC level a service needs (staff)
// @Tags admin
// @Accept json
// @Param code path string true "Service code"
// @Param body body map[string]string true "{\"kyc_level\": \"basic | full | full_driving_licence\"}"
// @Success 204
// @Router /api/admin/instant-services/{code}/kyc-level [put]
func (ctrl *KYCController) SetServiceLevel(c *fiber.Ctx) error {
	var body struct {
		Level string `json:"kyc_level"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(apperr.Body(ErrKYCInvalid))
	}
	if err := ctrl.kyc.SetServiceLevel(c.UserContext(), c.Params("code"), body.Level); err != nil {
		return fail(c, err)
	}
	access.Record(c, "instant_service.kyc_level", "instant_service", c.Params("code"), nil, map[string]string{"kyc_level": body.Level}, "")
	return c.SendStatus(fiber.StatusNoContent)
}
