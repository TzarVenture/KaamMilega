package policies

import (
	"km-backend/internal/access"
	"km-backend/internal/common/api"
	"km-backend/internal/config"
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
	app.Get("/api/policies/:slug", a.ctrl.Get)

	admin := app.Group("/api/admin/policies", middleware.AuthMiddleware(a.cfg.JWTSecret), middleware.RequireRole("admin"))
	admin.Get("/", access.RequirePermission(access.ContentManage), a.ctrl.AdminList)
	admin.Get("/:slug", access.RequirePermission(access.ContentManage), a.ctrl.AdminGet)
	admin.Put("/:slug", access.RequirePermission(access.ContentManage), a.ctrl.AdminPublish)
	admin.Get("/:slug/versions", access.RequirePermission(access.ContentManage), a.ctrl.AdminVersions)
	admin.Get("/:slug/versions/:version", access.RequirePermission(access.ContentManage), a.ctrl.AdminVersion)
}
