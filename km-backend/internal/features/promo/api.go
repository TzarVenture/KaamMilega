package promo

import (
	"km-backend/internal/access"
	"km-backend/internal/common/api"
	"km-backend/internal/config"
	"km-backend/internal/features/user"
	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
)

type Api struct {
	controller *Controller
	config     *config.Config
}

func NewApi(controller *Controller, cfg *config.Config) api.Route {
	return &Api{controller: controller, config: cfg}
}

func (a *Api) Setup(app *fiber.App) {
	auth := middleware.AuthMiddleware(a.config.JWTSecret)

	app.Post("/api/coupons/quote", auth, a.controller.Quote)

	admin := app.Group("/api/admin/coupons", auth, middleware.RequireRole(user.RoleAdmin))
	admin.Get("/", access.RequirePermission(access.FinanceConfig), a.controller.AdminCoupons)
	admin.Post("/", access.RequirePermission(access.FinanceConfig), a.controller.CreateCoupon)
	admin.Get("/redemptions", access.RequirePermission(access.FinanceConfig), a.controller.AdminRedemptions)
	admin.Put("/:id", access.RequirePermission(access.FinanceConfig), a.controller.UpdateCoupon)
}
