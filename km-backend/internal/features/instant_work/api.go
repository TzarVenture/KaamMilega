package instant_work

import (
	"log"
	"time"

	"km-backend/internal/access"
	common_api "km-backend/internal/common/api"
	"km-backend/internal/config"
	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
)

type InstantWorkApi struct {
	controller *InstantWorkController
	config     *config.Config
}

func NewInstantWorkApi(controller *InstantWorkController, config *config.Config) common_api.Route {
	return &InstantWorkApi{
		controller: controller,
		config:     config,
	}
}

func (api *InstantWorkApi) Setup(app *fiber.App) {
	jwtAuth := middleware.AuthMiddleware(api.config.JWTSecret)

	// The cities where bookings are taken, for admins
	app.Get("/api/admin/instant/service-areas", jwtAuth, middleware.RequireRole("admin"), access.RequirePermission(access.CatalogManage), api.controller.AdminServiceAreas)
	app.Patch("/api/admin/instant/service-areas/:code", jwtAuth, middleware.RequireRole("admin"), access.RequirePermission(access.CatalogManage), api.controller.AdminUpdateServiceArea)

	group := app.Group("/api/instant-work", jwtAuth, logSlowRequests)

	// The rate card: services and hourly prices
	group.Get("/services", api.controller.ListServices)
	group.Get("/areas", api.controller.CheckArea)

	// One booking by its id, for the hirer or the worker on it
	group.Get("/jobs/:id", api.controller.GetJob)
	// Its bill as a PDF, once finished and paid
	group.Get("/jobs/:id/receipt", api.controller.DownloadReceipt)

	// Safety (G13): SOS during a live booking, and reporting a problem with a booking
	group.Post("/jobs/:id/sos", api.controller.SendSOS)
	group.Post("/jobs/:id/report", api.controller.ReportProblem)
	group.Post("/jobs/:id/live-activity-token", api.controller.RegisterLiveActivity)
	group.Get("/my/reports", api.controller.MyReports)

	// Candidate endpoints
	group.Get("/candidate/status", api.controller.GetCandidateStatus)
	group.Post("/availability", api.controller.ToggleAvailability)
	group.Post("/location", api.controller.UpdateLocation)
	group.Get("/candidate/feed", api.controller.GetCandidateJobsFeed)
	group.Post("/claim", api.controller.ClaimGig)
	group.Put("/jobs/:id/decline", api.controller.DeclineOffer)
	group.Get("/candidate/active-job", api.controller.GetCandidateActiveJob)
	group.Get("/candidate/history", api.controller.GetCandidateHistory)
	group.Get("/candidate/ratings", api.controller.GetCandidateRatings)
	group.Put("/jobs/:id/arrived", api.controller.MarkArrived)
	group.Put("/jobs/:id/withdraw", api.controller.WithdrawJob)
	group.Put("/jobs/:id/start", api.controller.StartJob)
	group.Put("/jobs/:id/complete", api.controller.CompleteJob)
	group.Put("/jobs/:id/cash", api.controller.ConfirmCash)

	// Monetization pass endpoints (₹99 InstantPass)
	group.Post("/pass/pay-wallet", api.controller.PurchasePassWithWallet)
	group.Post("/pass/order", api.controller.CreatePassOrder)
	group.Post("/pass/verify", api.controller.VerifyPassPayment)
	group.Post("/pass/refund", api.controller.RefundPass)

	// Recruiter endpoints
	group.Get("/recruiter/radar", api.controller.GetNearbyCandidates)
	group.Post("/dispatch", api.controller.CreateSpotJob)
	group.Get("/recruiter/active-job", api.controller.GetRecruiterActiveJob)
	group.Get("/recruiter/history", api.controller.GetRecruiterHistory)
	group.Get("/recruiter/scheduled", api.controller.GetScheduledBookings)
	group.Put("/jobs/:id/finish", api.controller.FinishJob)
	group.Put("/jobs/:id/close", api.controller.CloseJob)
	group.Put("/jobs/:id/rate", api.controller.RateJob)
	group.Put("/jobs/:id/cancel", api.controller.CancelJob)
	// Bookings for several workers (G10): the whole booking, and calling all of it off
	group.Get("/groups/:id", api.controller.GetGroup)
	group.Put("/groups/:id/cancel", api.controller.CancelGroup)
	group.Get("/groups/:id/timeline", api.controller.GroupTimeline)

	// Proof of work (C01-C04): photos at the address and the booking timeline
	group.Post("/jobs/:id/photos", api.controller.AddJobPhoto)
	group.Get("/jobs/:id/photos", api.controller.ListJobPhotos)
	group.Delete("/jobs/:id/photos/:photoId", api.controller.DeleteJobPhoto)
	group.Get("/jobs/:id/timeline", api.controller.JobTimeline)
	group.Post("/jobs/:id/book-again", api.controller.BookAgain)
}

// slowRequest is how long an Instant Milega call may take before it is logged
const slowRequest = time.Second

// logSlowRequests logs Instant Milega calls slower than slowRequest, by route pattern (no ids or
// user data), so slow screens show up in the server logs
func logSlowRequests(c *fiber.Ctx) error {
	start := time.Now()
	err := c.Next()
	if took := time.Since(start); took > slowRequest {
		log.Printf("instant work: slow request %s %s took %s (status %d)", c.Method(), c.Route().Path, took.Round(time.Millisecond), c.Response().StatusCode())
	}
	return err
}