package application

import (
	"km-backend/internal/access"

	"km-backend/internal/common/api"
	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
)

type ApplicationApi struct {
	controller *ApplicationController
}

func NewApplicationApi(controller *ApplicationController) api.Route {
	return &ApplicationApi{controller: controller}
}

func (api *ApplicationApi) Setup(app *fiber.App) {
	protected := app.Group("/api/applications", middleware.AuthMiddleware(api.controller.config.JWTSecret))

	// Candidate applies for a job
	protected.Post("/", api.controller.CreateApplication)

	// Candidate checks if already applied for a job
	protected.Get("/check/:jobId", api.controller.CheckApplicationStatus)

	// Candidate sees their applications
	protected.Get("/my", api.controller.GetMyApplications)

	// Recruiter sees applications for a job (jobId query param or path param?)
	// Let's use /api/applications/job/:jobId
	protected.Get("/job/:jobId", api.controller.GetJobApplications)
	// The same list for staff (admin Jobs page), with the staff sign-in
	app.Get("/api/admin/jobs/:jobId/applications", access.StaffAuth(), access.RequirePermission(access.JobsModerate), api.controller.GetJobApplications)
	protected.Get("/recruiter/all", api.controller.GetRecruiterApplications) // New route
	// Employer portal: paged, searchable applicant list with stage counts; bulk moves; private review
	protected.Get("/recruiter/pipeline", middleware.RequireRole("recruiter", "expert", "admin"), api.controller.Pipeline)
	protected.Get("/recruiter/export", middleware.RequireRole("recruiter", "expert", "admin"), api.controller.Export)
	protected.Post("/recruiter/bulk-status", middleware.RequireRole("recruiter", "expert", "admin"), api.controller.BulkStatus)
	protected.Patch("/:id/review", middleware.RequireRole("recruiter", "expert", "admin"), api.controller.Review)

	// Recruiter updates application status
	protected.Patch("/:id/status", api.controller.UpdateApplicationStatus)

	// Candidate withdraws their application (the employer is told)
	protected.Post("/:id/withdraw", api.controller.Withdraw)
}
