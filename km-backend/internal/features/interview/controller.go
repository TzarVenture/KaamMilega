package interview

import (
	"km-backend/internal/access"
	"km-backend/internal/common/apperr"
	"km-backend/internal/config"

	"github.com/gofiber/fiber/v2"
)

type InterviewController struct {
	service *InterviewService
	config  *config.Config
}

func NewInterviewController(service *InterviewService, config *config.Config) *InterviewController {
	return &InterviewController{service: service, config: config}
}

func (c *InterviewController) ScheduleInterview(ctx *fiber.Ctx) error {
	var req ScheduleInterviewRequest
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	userID, ok := ctx.Locals("user_id").(string)
	if !ok {
		return ctx.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	interview, err := c.service.ScheduleInterview(ctx.Context(), &req, userID)
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	return ctx.Status(fiber.StatusCreated).JSON(interview)
}

func (c *InterviewController) GetMyInterviews(ctx *fiber.Ctx) error {
	userID, ok := ctx.Locals("user_id").(string)
	if !ok {
		return ctx.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	interviews, err := c.service.GetMyInterviews(ctx.Context(), userID)
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	// ?as=candidate: only the interviews this member is invited to (not ones they scheduled as an employer)
	if ctx.Query("as") == "candidate" {
		mine := interviews[:0]
		for _, in := range interviews {
			if in.CandidateID == userID {
				mine = append(mine, in)
			}
		}
		interviews = mine
	}
	return ctx.JSON(interviews)
}

func (c *InterviewController) UpdateInterviewStatus(ctx *fiber.Ctx) error {
	id := ctx.Params("id")
	var req UpdateInterviewStatusRequest
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	userID, ok := ctx.Locals("user_id").(string)
	if !ok {
		return ctx.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	interview, err := c.service.UpdateInterviewStatus(ctx.Context(), id, req.Status, userID, access.Allows(ctx, access.JobsModerate))
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(interview)
}

func (c *InterviewController) UpdateInterview(ctx *fiber.Ctx) error {
	id := ctx.Params("id")
	var req UpdateInterviewRequest
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	userID, ok := ctx.Locals("user_id").(string)
	if !ok {
		return ctx.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	interview, err := c.service.UpdateInterview(ctx.Context(), id, &req, userID)
	if err != nil {
		if err.Error() == "interview not found" {
			return ctx.Status(fiber.StatusNotFound).JSON(apperr.Body(err))
		}
		if err.Error() == "unauthorized to update this interview" {
			return ctx.Status(fiber.StatusForbidden).JSON(apperr.Body(err))
		}
		return ctx.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	return ctx.JSON(interview)
}

func (c *InterviewController) DeleteInterview(ctx *fiber.Ctx) error {
	id := ctx.Params("id")
	userID, ok := ctx.Locals("user_id").(string)
	if !ok {
		return ctx.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	err := c.service.DeleteInterview(ctx.Context(), id, userID)
	if err != nil {
		if err.Error() == "interview not found" {
			return ctx.Status(fiber.StatusNotFound).JSON(apperr.Body(err))
		}
		if err.Error() == "unauthorized to delete this interview" {
			return ctx.Status(fiber.StatusForbidden).JSON(apperr.Body(err))
		}
		return ctx.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	return ctx.JSON(fiber.Map{"message": "Interview deleted successfully"})
}
