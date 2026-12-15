package company

import (
	"km-backend/internal/access"
	"km-backend/internal/common/api"
	"km-backend/internal/middleware"

	"km-backend/internal/config"

	"github.com/gofiber/fiber/v2"
)

type CompanyApi struct {
	controller *CompanyController
	config     *config.Config
}

func NewCompanyApi(controller *CompanyController, config *config.Config) api.Route {
	return &CompanyApi{
		controller: controller,
		config:     config,
	}
}

func (api *CompanyApi) Setup(app *fiber.App) {
	// Protected routes (Admin only?)
	// Or maybe recruiters can see their own?
	// For /admin/companies, it should be admin only.

	// Public routes
	publicRoutes := app.Group("/api/companies")
	publicRoutes.Get("/top", api.controller.GetTopCompanies)
	publicRoutes.Get("/", api.controller.GetTopCompanies)
	publicRoutes.Get("/:id", api.controller.GetPublicCompany) // after /top, so "top" isn't read as an id

	// Group for admin company management
	adminRoutes := app.Group("/api/admin/companies", middleware.AuthMiddleware(api.config.JWTSecret), middleware.RequireRole("admin"))

	adminRoutes.Get("/", access.RequirePermission(access.CompaniesVerify), api.controller.GetCompanies)
	adminRoutes.Post("/", access.RequirePermission(access.CompaniesVerify), api.controller.CreateCompany) // Create new profile
	adminRoutes.Get("/:id", access.RequirePermission(access.CompaniesVerify), api.controller.GetCompany)
	adminRoutes.Patch("/:id", access.RequirePermission(access.CompaniesVerify), api.controller.UpdateCompany)
	adminRoutes.Put("/:id", access.RequirePermission(access.CompaniesVerify), api.controller.UpdateCompany)
	adminRoutes.Delete("/:id", access.RequirePermission(access.CompaniesVerify), api.controller.DeleteCompany)
}
