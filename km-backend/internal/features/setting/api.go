package setting

import (
	"km-backend/internal/access"
	"km-backend/internal/config"

	"github.com/gofiber/fiber/v2"
)

type SettingApi struct {
	controller *SettingController
	config     *config.Config
}

func NewSettingApi(controller *SettingController, cfg *config.Config) *SettingApi {
	return &SettingApi{
		controller: controller,
		config:     cfg,
	}
}

func (api *SettingApi) Setup(app *fiber.App) {
	// Platform settings hold provider keys (the SMS API key), so reading and writing them is for
	// admins only. They live under /api/admin so they never catch the member routes at
	// /api/settings/me (user feature), which register after this one.
	admin := app.Group("/api/admin/settings", access.StaffAuth())
	admin.Get("/:key", access.RequirePermission(access.SettingsManage), api.controller.GetValue)
	admin.Post("/:key", access.RequirePermission(access.SettingsManage), api.controller.SetValue)
}
