package mentorship

import (
	"km-backend/internal/access"

	"github.com/gofiber/fiber/v2"
	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
)

type MentorshipController struct {
	service MentorshipService
	config  *config.Config
}

func NewMentorshipController(service MentorshipService, config *config.Config) *MentorshipController {
	return &MentorshipController{service: service, config: config}
}

func (c *MentorshipController) CreateMentorship(ctx *fiber.Ctx) error {
	var req CreateMentorshipRequest
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	expertID := ctx.Locals("user_id").(string)
	m, err := c.service.CreateMentorship(ctx.Context(), expertID, req)
	if err != nil {
		return ctx.Status(sessionErrorStatus(err)).JSON(apperr.Body(err))
	}
	return ctx.Status(fiber.StatusCreated).JSON(m)
}

func (c *MentorshipController) ListMentorships(ctx *fiber.Ctx) error {
	category := ctx.Query("category")
	ms, err := c.service.ListMentorships(ctx.Context(), category)
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(ms)
}

func (c *MentorshipController) GetMentorship(ctx *fiber.Ctx) error {
	id := ctx.Params("id")
	m, err := c.service.GetMentorship(ctx.Context(), id)
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	if m == nil {
		return ctx.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Mentorship not found"})
	}
	return ctx.JSON(m)
}

func (c *MentorshipController) GetMyMentorships(ctx *fiber.Ctx) error {
	expertID := ctx.Locals("user_id").(string)
	ms, err := c.service.GetMentorshipsByExpert(ctx.Context(), expertID)
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(ms)
}

func (c *MentorshipController) UpdateMentorship(ctx *fiber.Ctx) error {
	id := ctx.Params("id")
	var req CreateMentorshipRequest
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	expertID := ctx.Locals("user_id").(string)
	m, err := c.service.UpdateMentorship(ctx.Context(), expertID, id, req)
	if err != nil {
		return ctx.Status(sessionErrorStatus(err)).JSON(apperr.Body(err))
	}
	return ctx.JSON(m)
}

func (c *MentorshipController) DeleteMentorship(ctx *fiber.Ctx) error {
	id := ctx.Params("id")
	expertID := ctx.Locals("user_id").(string)
	if err := c.service.DeleteMentorship(ctx.Context(), expertID, id); err != nil {
		return ctx.Status(sessionErrorStatus(err)).JSON(apperr.Body(err))
	}
	return ctx.SendStatus(fiber.StatusNoContent)
}

func (c *MentorshipController) BookSession(ctx *fiber.Ctx) error {
	var req BookMentorshipRequest
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	userID := ctx.Locals("user_id").(string)
	booking, err := c.service.BookSession(ctx.Context(), userID, req)
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.Status(fiber.StatusCreated).JSON(booking)
}

// BookWithWallet godoc
// @Summary Book 1-on-1 mentorship session with wallet balance
// @Tags mentorship
// @Accept json
// @Produce json
// @Router /api/mentorships/book-wallet [post]
func (c *MentorshipController) BookWithWallet(ctx *fiber.Ctx) error {
	var req BookWithWalletRequest
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	userID := ctx.Locals("user_id").(string)
	booking, walletSummary, err := c.service.BookWithWallet(ctx.Context(), userID, req)
	if err != nil {
		return apperr.Respond(ctx, err)
	}

	return ctx.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "Session booked successfully via wallet",
		"booking": booking,
		"wallet":  walletSummary,
	})
}

// CreateBookingOrder godoc
// @Summary Create a Razorpay order for mentorship session checkout
// @Tags mentorship
// @Accept json
// @Produce json
// @Router /api/mentorships/create-order [post]
func (c *MentorshipController) CreateBookingOrder(ctx *fiber.Ctx) error {
	var req CreateMentorshipOrderRequest
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	userID := ctx.Locals("user_id").(string)
	orderRes, err := c.service.CreateBookingOrder(ctx.Context(), userID, req)
	if err != nil {
		return apperr.Respond(ctx, err)
	}

	return ctx.Status(fiber.StatusOK).JSON(orderRes)
}

// VerifyBookingPayment godoc
// @Summary Verify Razorpay payment and confirm mentorship booking
// @Tags mentorship
// @Accept json
// @Produce json
// @Router /api/mentorships/verify-payment [post]
func (c *MentorshipController) VerifyBookingPayment(ctx *fiber.Ctx) error {
	var req VerifyMentorshipPaymentRequest
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	userID := ctx.Locals("user_id").(string)
	booking, err := c.service.VerifyBookingPayment(ctx.Context(), userID, req)
	if err != nil {
		return apperr.Respond(ctx, err)
	}

	return ctx.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "Payment verified and session booked successfully",
		"booking": booking,
	})
}

func (c *MentorshipController) GetMyBookings(ctx *fiber.Ctx) error {
	userID := ctx.Locals("user_id").(string)
	bookings, err := c.service.GetUserBookings(ctx.Context(), userID)
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(bookings)
}

func (c *MentorshipController) GetExpertBookings(ctx *fiber.Ctx) error {
	expertID := ctx.Locals("user_id").(string)
	bookings, err := c.service.GetExpertBookings(ctx.Context(), expertID)
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(bookings)
}

func (c *MentorshipController) UpdateBookingStatus(ctx *fiber.Ctx) error {
	id := ctx.Params("id")
	status := ctx.Query("status")
	var body struct {
		Status      string `json:"status"`
		MeetingLink string `json:"meeting_link"`
	}
	if err := ctx.BodyParser(&body); err == nil {
		if status == "" && body.Status != "" {
			status = body.Status
		}
	}
	expertID := ctx.Locals("user_id").(string)

	if body.MeetingLink != "" {
		_ = c.service.UpdateMeetingLink(ctx.Context(), expertID, id, body.MeetingLink)
	}

	if status != "" {
		if err := c.service.UpdateBookingStatus(ctx.Context(), expertID, id, status); err != nil {
			return apperr.Respond(ctx, err)
		}
	}
	return ctx.JSON(fiber.Map{
		"message": "Booking updated successfully",
		"status":  status,
	})
}

func (c *MentorshipController) UpdateMeetingLink(ctx *fiber.Ctx) error {
	id := ctx.Params("id")
	var body struct {
		MeetingLink string `json:"meeting_link"`
	}
	if err := ctx.BodyParser(&body); err != nil || body.MeetingLink == "" {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "meeting_link is required"})
	}
	expertID := ctx.Locals("user_id").(string)
	if err := c.service.UpdateMeetingLink(ctx.Context(), expertID, id, body.MeetingLink); err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(fiber.Map{
		"message":      "Meeting link updated successfully",
		"meeting_link": body.MeetingLink,
	})
}

func (c *MentorshipController) UpdateAvailability(ctx *fiber.Ctx) error {
	var req []AvailabilityRequest
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	expertID := ctx.Locals("user_id").(string)
	if err := c.service.UpdateAvailability(ctx.Context(), expertID, req); err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.SendStatus(fiber.StatusOK)
}

func (c *MentorshipController) GetAvailability(ctx *fiber.Ctx) error {
	expertID := ctx.Params("expert_id")
	if expertID == "" {
		expertID = ctx.Locals("user_id").(string)
	}
	avails, err := c.service.GetAvailability(ctx.Context(), expertID)
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(avails)
}

func (c *MentorshipController) SubmitBookingReview(ctx *fiber.Ctx) error {
	bookingID := ctx.Params("id")
	var req SubmitBookingReviewRequest
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	userID := ctx.Locals("user_id").(string)
	if err := c.service.SubmitBookingReview(ctx.Context(), userID, bookingID, req); err != nil {
		return apperr.Respond(ctx, err)
	}

	return ctx.JSON(fiber.Map{
		"message": "Review submitted successfully",
	})
}

func (c *MentorshipController) GetMentorshipReviews(ctx *fiber.Ctx) error {
	id := ctx.Params("id")
	resp, err := c.service.GetMentorshipReviews(ctx.Context(), id)
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(resp)
}

func (c *MentorshipController) GetExpertReviews(ctx *fiber.Ctx) error {
	expertID := ctx.Params("expert_id")
	resp, err := c.service.GetExpertReviews(ctx.Context(), expertID)
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(resp)
}

// ConfirmSession lets the mentee confirm the session happened, which pays the mentor
func (c *MentorshipController) ConfirmSession(ctx *fiber.Ctx) error {
	userID := ctx.Locals("user_id").(string)
	if err := c.service.ConfirmSession(ctx.Context(), userID, ctx.Params("id")); err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(fiber.Map{"status": BookingCompleted})
}

// ReportSession lets the mentee hold the payment and report a problem
func (c *MentorshipController) ReportSession(ctx *fiber.Ctx) error {
	var req ReportSessionRequest
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	userID := ctx.Locals("user_id").(string)
	if err := c.service.ReportSession(ctx.Context(), userID, ctx.Params("id"), req.Reason); err != nil {
		return apperr.Respond(ctx, err)
	}
	access.Notify(access.Alert{Kind: "session.reported", Permission: access.ReportsView, Title: "A mentorship session was reported",
		Body: "The session's payment is on hold until an admin decides.", Link: "/admin/session-reports", TargetType: "booking", TargetID: ctx.Params("id")})
	return ctx.JSON(fiber.Map{"status": BookingReported})
}

// GetReportedBookings lists sessions waiting for an admin decision
func (c *MentorshipController) GetReportedBookings(ctx *fiber.Ctx) error {
	bookings, err := c.service.GetReportedBookings(ctx.Context())
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(fiber.Map{"bookings": bookings})
}

// ResolveReport records an admin's decision on a reported session
func (c *MentorshipController) ResolveReport(ctx *fiber.Ctx) error {
	var req ResolveReportRequest
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	adminID := ctx.Locals("user_id").(string)
	if err := c.service.ResolveReport(ctx.Context(), adminID, ctx.Params("id"), req); err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(fiber.Map{"message": "Report resolved"})
}

// ListHeldExperts lists the Experts on hold after too many low reviews
func (c *MentorshipController) ListHeldExperts(ctx *fiber.Ctx) error {
	experts, err := c.service.ListHeldExperts(ctx.Context())
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(fiber.Map{"experts": experts})
}

// LiftExpertHold lets an Expert on hold take bookings again
func (c *MentorshipController) LiftExpertHold(ctx *fiber.Ctx) error {
	adminID := ctx.Locals("user_id").(string)
	if err := c.service.LiftExpertHold(ctx.Context(), adminID, ctx.Params("id")); err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(fiber.Map{"message": "Hold lifted"})
}
