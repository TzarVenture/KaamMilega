package question

import (
	"km-backend/internal/access"
	"km-backend/internal/common/api"
	"km-backend/internal/config"
	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
)

type QuestionApi struct {
	controller *QuestionController
	config     *config.Config
}

func NewQuestionApi(controller *QuestionController, config *config.Config) api.Route {
	return &QuestionApi{controller: controller, config: config}
}

func (api *QuestionApi) Setup(app *fiber.App) {
	// Public FAQ endpoint for all visitors (logged in or logged out)
	app.Get("/api/questions", api.controller.GetQuestions)
	protected := app.Group("/api/admin/questions", middleware.AuthMiddleware(api.config.JWTSecret), middleware.RequireRole("admin"))
	protected.Get("/", access.RequirePermission(access.ContentManage), api.controller.GetQuestions)
	protected.Get("/:id", access.RequirePermission(access.ContentManage), api.controller.GetQuestion)
	protected.Post("/", access.RequirePermission(access.ContentManage), api.controller.CreateQuestion)
	protected.Patch("/:id", access.RequirePermission(access.ContentManage), api.controller.UpdateQuestion)
	protected.Delete("/:id", access.RequirePermission(access.ContentManage), api.controller.DeleteQuestion)
}
