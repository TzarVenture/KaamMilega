package ads

import (
	"km-backend/internal/access"
	"km-backend/internal/common/api"
	"km-backend/internal/config"
	"km-backend/internal/features/analytics"
	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
)

type Api struct {
	ctrl *Controller
	cfg  *config.Config
}

func NewApi(ctrl *Controller, cfg *config.Config) api.Route {
	return &Api{ctrl: ctrl, cfg: cfg}
}

func (a *Api) Setup(app *fiber.App) {
	optional := middleware.OptionalAuthMiddleware(a.cfg.JWTSecret)
	// Signed-out visitors get the anonymous ID the frequency cap and counts go by
	visitor := analytics.VisitorCookieMiddleware(a.cfg.Environment == "production")

	public := app.Group("/api/ads")
	public.Get("/", optional, visitor, a.ctrl.Serve)
	public.Post("/:id/impression", optional, a.ctrl.Impression)
	public.Get("/:id/click", optional, a.ctrl.Click)

	admin := app.Group("/api/admin/ads", middleware.AuthMiddleware(a.cfg.JWTSecret), middleware.RequireRole("admin"))
	admin.Get("/", access.RequirePermission(access.AdsManage), a.ctrl.AdminList)
	admin.Post("/", access.RequirePermission(access.AdsManage), a.ctrl.AdminCreate)
	admin.Get("/:id", access.RequirePermission(access.AdsManage), a.ctrl.AdminGet)
	admin.Put("/:id", access.RequirePermission(access.AdsManage), a.ctrl.AdminUpdate)
	admin.Patch("/:id/status", access.RequirePermission(access.AdsManage), a.ctrl.AdminSetStatus)
	admin.Delete("/:id", access.RequirePermission(access.AdsManage), a.ctrl.AdminDelete)
	admin.Get("/:id/stats", access.RequirePermission(access.AdsManage), a.ctrl.AdminStats)
}
