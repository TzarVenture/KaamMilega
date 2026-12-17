package instant_work

import (
	"context"
	"errors"
	"log"
	"math"
	"strconv"
	"strings"
	"time"

	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/features/analytics"
	"km-backend/internal/features/promo"
	"km-backend/internal/features/wallet"
	"km-backend/internal/maps"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type InstantWorkController struct {
	service InstantWorkService
	config  *config.Config
	stats   analytics.Service
}

func NewInstantWorkController(service InstantWorkService, config *config.Config, stats analytics.Service) *InstantWorkController {
	return &InstantWorkController{
		service: service,
		config:  config,
		stats:   stats,
	}
}

func parseUserID(c *fiber.Ctx) (primitive.ObjectID, error) {
	val := c.Locals("user_id")
	if val == nil {
		return primitive.NilObjectID, errors.New("unauthorized")
	}
	str, ok := val.(string)
	if !ok || str == "" {
		return primitive.NilObjectID, errors.New("unauthorized")
	}
	return primitive.ObjectIDFromHex(str)
}

// fail sends err with the status that fits it
func fail(c *fiber.Ctx, err error) error {
	status := fiber.StatusInternalServerError
	switch {
	case errors.Is(err, ErrTooFar):
		body := apperr.Body(err)
		var far *TooFarError
		if errors.As(err, &far) {
			body["distance_m"] = math.Round(far.DistanceM)
		}
		return c.Status(fiber.StatusUnprocessableEntity).JSON(body)
	case errors.As(err, new(*EligibilityError)):
		var el *EligibilityError
		errors.As(err, &el)
		body := apperr.Body(err)
		body["reasons"] = el.Reasons
		return c.Status(fiber.StatusBadRequest).JSON(body)
	case errors.Is(err, ErrKYCSelfReview):
		status = fiber.StatusForbidden
	case errors.Is(err, ErrKYCInProgress), errors.Is(err, ErrKYCWrongState):
		status = fiber.StatusConflict
	case errors.Is(err, ErrKYCNotFound):
		status = fiber.StatusNotFound
	case errors.Is(err, ErrPassRequired), errors.Is(err, ErrPassQuotaExhausted):
		return c.Status(fiber.StatusPaymentRequired).JSON(fiber.Map{
			"error":         err.Error(),
			"code":          apperr.CodeOf(err),
			"requires_pass": true,
			"price_inr":     passPriceINR,
			"quota_total":   passQuota,
		})
	case errors.Is(err, ErrJobNotFound), errors.Is(err, ErrNoPassToRefund), errors.Is(err, ErrGroupNotFound), errors.Is(err, ErrServiceAreaNotFound):
		status = fiber.StatusNotFound
	case errors.Is(err, ErrUnauthorizedJob):
		status = fiber.StatusForbidden
	case errors.Is(err, ErrGigUnavailable), errors.Is(err, ErrAlreadyOnGig), errors.Is(err, ErrOpenJobExists),
		errors.Is(err, ErrJobWrongState), errors.Is(err, ErrJobNotCompleted), errors.Is(err, ErrPassAlreadyActive),
		errors.Is(err, ErrSelfClaim), errors.Is(err, ErrAlreadyRated), errors.Is(err, ErrOfferGone), errors.Is(err, ErrCashNeedsCredits), errors.Is(err, ErrTooManyScheduled),
		errors.Is(err, ErrPassUsed), errors.Is(err, ErrPassRefundTooLate), errors.Is(err, ErrPassAlreadyRefunded), errors.Is(err, promo.ErrCashbackSpent), errors.Is(err, wallet.ErrRefundDisputeOpen),
		errors.Is(err, ErrServiceAreaLast):
		status = fiber.StatusConflict
	case errors.Is(err, maps.ErrUnavailable), errors.Is(err, maps.ErrDailyLimit), errors.Is(err, maps.ErrDisabled):
		status = fiber.StatusServiceUnavailable
	case apperr.CodeOf(err) != "":
		status = fiber.StatusBadRequest
	}
	if status == fiber.StatusInternalServerError {
		log.Printf("instant work: %v", err)
		return c.Status(status).JSON(fiber.Map{"error": "something went wrong, please try again"})
	}
	return c.Status(status).JSON(apperr.Body(err))
}

func jobIDParam(c *fiber.Ctx) (primitive.ObjectID, error) {
	id, err := primitive.ObjectIDFromHex(c.Params("id"))
	if err != nil {
		return id, ErrJobNotFound
	}
	return id, nil
}

// queryFloat reads a number from the query string, or NaN when it's missing or not a number
func queryFloat(c *fiber.Ctx, key string) float64 {
	v, err := strconv.ParseFloat(c.Query(key), 64)
	if err != nil {
		return math.NaN()
	}
	return v
}

// GetCandidateStatus returns live availability, active pass status and quota
func (ctrl *InstantWorkController) GetCandidateStatus(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}

	status, err := ctrl.service.GetCandidateStatus(c.Context(), userID)
	if err != nil {
		return fail(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(status)
}

// ToggleAvailability toggles Free Now availability and validates active pass quota
func (ctrl *InstantWorkController) ToggleAvailability(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}

	var req ToggleAvailabilityRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request payload"})
	}

	worker, err := ctrl.service.ToggleAvailability(c.Context(), userID, req)
	if err != nil {
		return fail(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(worker)
}

// UpdateLocation handles 30s background GPS heartbeats from candidate's browser
func (ctrl *InstantWorkController) UpdateLocation(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}

	var req LocationPingRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid coordinates payload"})
	}

	if err := ctrl.service.UpdateLocation(c.Context(), userID, req); err != nil {
		return fail(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true})
}

// GetNearbyCandidates returns active candidates within radius with 100-180m privacy jitter
func (ctrl *InstantWorkController) GetNearbyCandidates(c *fiber.Ctx) error {
	lng, lat, radiusKm := queryFloat(c, "lng"), queryFloat(c, "lat"), queryFloat(c, "radius_km")
	skill := c.Query("skill", "")

	candidates, err := ctrl.service.GetNearbyCandidatesForRecruiter(c.Context(), lng, lat, radiusKm, skill)
	if err != nil {
		return fail(c, err)
	}
	ctrl.recordSearchAppearances(c, candidates)

	return c.Status(fiber.StatusOK).JSON(candidates)
}

// recordSearchAppearances counts the workers a recruiter's radar search returned as search
// appearances for them, in the background. Each worker counts once a day per recruiter, so the
// radar refreshing doesn't add up.
func (ctrl *InstantWorkController) recordSearchAppearances(c *fiber.Ctx, found []NearbyCandidateResult) {
	if ctrl.stats == nil || len(found) == 0 || hasAdminRole(c) {
		return
	}
	searcher, err := parseUserID(c)
	if err != nil {
		return
	}
	ids := make([]primitive.ObjectID, 0, len(found))
	for _, f := range found {
		ids = append(ids, f.UserID)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := ctrl.stats.RecordSearchAppearances(ctx, searcher, ids); err != nil {
			log.Printf("analytics: recording radar search appearances: %v", err)
		}
	}()
}

func hasAdminRole(c *fiber.Ctx) bool {
	switch roles := c.Locals("roles").(type) {
	case []string:
		for _, r := range roles {
			if r == "admin" {
				return true
			}
		}
	case []interface{}:
		for _, r := range roles {
			if s, ok := r.(string); ok && s == "admin" {
				return true
			}
		}
	}
	return false
}

// PurchasePassWithWallet activates the ₹99 pass directly from the user's KaamMilega wallet balance
func (ctrl *InstantWorkController) PurchasePassWithWallet(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}

	var body PassPurchaseRequest
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&body); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"code": "INVALID_REQUEST", "error": "Invalid request body"})
		}
	}

	pass, summary, receipt, err := ctrl.service.PurchasePassWithWallet(c.Context(), userID, body.CouponCode)
	if err != nil {
		return fail(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"pass":           pass,
		"wallet_summary": summary,
		"receipt":        receipt,
		"message":        "InstantPass activated successfully from wallet balance",
	})
}

// CreatePassOrder creates a ₹99 order for 10 guaranteed dispatches
func (ctrl *InstantWorkController) CreatePassOrder(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}

	var body PassPurchaseRequest
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&body); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"code": "INVALID_REQUEST", "error": "Invalid request body"})
		}
	}

	resp, err := ctrl.service.CreatePassOrder(c.Context(), userID, body.CouponCode)
	if err != nil {
		return fail(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(resp)
}

// VerifyPassPayment validates Razorpay signature and activates pass
func (ctrl *InstantWorkController) VerifyPassPayment(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}

	var req VerifyPassPaymentRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid verification payload"})
	}

	pass, err := ctrl.service.VerifyPassPayment(c.Context(), userID, req)
	if err != nil {
		return fail(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(pass)
}

// RefundPass godoc
// @Summary Refund my InstantPass (bought under 24 hours ago and unused)
// @Description Automatic. Wallet payment: status "refunded", money back in the wallet now. Razorpay payment: status "refund_processing", back to the card/UPI in 5-7 working days.
// @Tags Instant Work
// @Security BearerAuth
// @Produce json
// @Success 200 {object} PassRefundResponse
// @Failure 404 {object} map[string]string "PASS_NOT_FOUND"
// @Failure 409 {object} map[string]string "PASS_USED, PASS_REFUND_WINDOW_CLOSED, PASS_ALREADY_REFUNDED, COUPON_CASHBACK_SPENT, REFUND_DISPUTE_OPEN"
// @Router /api/instant-work/pass/refund [post]
func (ctrl *InstantWorkController) RefundPass(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	resp, err := ctrl.service.RefundPass(c.Context(), userID)
	if err != nil {
		return fail(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(resp)
}

// CreateSpotJob posts an urgent spot hiring demand
func (ctrl *InstantWorkController) CreateSpotJob(c *fiber.Ctx) error {
	recruiterID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}

	var req CreateInstantJobRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid spot job payload"})
	}
	req.Language = maps.Language(c.Query("lang"), c.Get(fiber.HeaderAcceptLanguage))

	job, err := ctrl.service.CreateSpotJob(c.Context(), recruiterID, req)
	if err != nil {
		return fail(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(job)
}

// GetCandidateJobsFeed returns nearby open spot jobs for candidate
func (ctrl *InstantWorkController) GetCandidateJobsFeed(c *fiber.Ctx) error {
	candidateID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}

	lng, lat, radiusKm := queryFloat(c, "lng"), queryFloat(c, "lat"), queryFloat(c, "radius_km")
	skill := c.Query("skill", "")

	jobs, err := ctrl.service.GetNearbyJobsForCandidate(c.Context(), candidateID, lng, lat, radiusKm, skill)
	if err != nil {
		return fail(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(jobs)
}

// ClaimGig executes atomic CAS match locking
func (ctrl *InstantWorkController) ClaimGig(c *fiber.Ctx) error {
	candidateID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}

	var req ClaimGigRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid claim payload"})
	}

	jobID, err := primitive.ObjectIDFromHex(req.JobID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid job ID"})
	}

	job, err := ctrl.service.ClaimSpotGig(c.Context(), candidateID, jobID)
	if err != nil {
		return fail(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(job)
}

// GetCandidateActiveJob retrieves candidate's current active gig
func (ctrl *InstantWorkController) GetCandidateActiveJob(c *fiber.Ctx) error {
	candidateID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}

	job, err := ctrl.service.GetActiveJobForCandidate(c.Context(), candidateID)
	if err != nil {
		return fail(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(job)
}

// GetRecruiterActiveJob retrieves recruiter's current active spot gig
func (ctrl *InstantWorkController) GetRecruiterActiveJob(c *fiber.Ctx) error {
	recruiterID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}

	job, err := ctrl.service.GetActiveJobForRecruiter(c.Context(), recruiterID)
	if err != nil {
		return fail(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(job)
}

// GetJob is one booking by its id, any status, for its hirer or its worker; 404 for anyone else
func (ctrl *InstantWorkController) GetJob(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	job, err := ctrl.service.GetJob(c.Context(), userID, jobID)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(job)
}

// GetRecruiterHistory lists the hirer's past bookings, newest first (?limit=, ?before=)
func (ctrl *InstantWorkController) GetRecruiterHistory(c *fiber.Ctx) error {
	return listPage(c, ctrl.service.RecruiterHistory)
}

// GetCandidateHistory lists the worker's past kaam, newest first (?limit=, ?before=)
func (ctrl *InstantWorkController) GetCandidateHistory(c *fiber.Ctx) error {
	return listPage(c, ctrl.service.CandidateHistory)
}

// GetCandidateRatings lists the worker's own reviews, newest rating first, with their average,
// count and star counts (?limit=, ?before=)
func (ctrl *InstantWorkController) GetCandidateRatings(c *fiber.Ctx) error {
	return listPage(c, ctrl.service.CandidateRatings)
}

// listPage reads the paging query (limit 1-50, default 20; before = next_before of the last page)
// and answers with one page from list
func listPage[T any](c *fiber.Ctx, list func(ctx context.Context, userID primitive.ObjectID, before *primitive.ObjectID, limit int) (T, error)) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	var before *primitive.ObjectID
	if raw := c.Query("before"); raw != "" {
		id, err := primitive.ObjectIDFromHex(raw)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "before must be the next_before value of the last page"})
		}
		before = &id
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	page, err := list(c.Context(), userID, before, limit)
	if err != nil {
		return fail(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(page)
}

// CompleteJob marks gig as completed by candidate
func (ctrl *InstantWorkController) CompleteJob(c *fiber.Ctx) error {
	candidateID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}

	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}

	var body gigCodeRequest
	_ = c.BodyParser(&body)
	job, err := ctrl.service.CompleteSpotJob(c.Context(), candidateID, jobID, body.Code)
	if err != nil {
		return fail(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(job)
}

// CloseJob marks gig closed and settled by recruiter
func (ctrl *InstantWorkController) CloseJob(c *fiber.Ctx) error {
	recruiterID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}

	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}

	job, err := ctrl.service.CloseSpotJob(c.Context(), recruiterID, jobID)
	if err != nil {
		return fail(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(job)
}

// CancelJob withdraws a spot job no worker has accepted yet
func (ctrl *InstantWorkController) CancelJob(c *fiber.Ctx) error {
	recruiterID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	job, err := ctrl.service.CancelSpotJob(c.Context(), recruiterID, jobID)
	if err != nil {
		return fail(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(job)
}

// gigCodeRequest carries the 4-digit code the hirer reads out
type gigCodeRequest struct {
	Code string `json:"code"`
}

type rateGigRequest struct {
	Rating  int    `json:"rating"`
	Comment string `json:"comment"`
}

// ListServices returns the rate card: the services that can be booked and their hourly price
func (ctrl *InstantWorkController) ListServices(c *fiber.Ctx) error {
	list, err := ctrl.service.ListServices(c.Context())
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(fiber.Map{"services": list})
}

// CheckArea lists the cities where bookings are taken; with ?lat=&lng= it also says whether that
// point is inside one, so the app can show "not in your area yet" before the booking form
func (ctrl *InstantWorkController) CheckArea(c *fiber.Ctx) error {
	var lat, lng *float64
	if c.Query("lat") != "" || c.Query("lng") != "" {
		la, errLat := strconv.ParseFloat(c.Query("lat"), 64)
		ln, errLng := strconv.ParseFloat(c.Query("lng"), 64)
		if errLat != nil || errLng != nil {
			return fail(c, ErrInvalidLocation)
		}
		lat, lng = &la, &ln
	}
	out, err := ctrl.service.CheckArea(c.Context(), lat, lng)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(out)
}

// DeclineOffer is the worker turning down the booking offered to them; it goes to the next worker
func (ctrl *InstantWorkController) DeclineOffer(c *fiber.Ctx) error {
	workerID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	if err := ctrl.service.DeclineOffer(c.Context(), workerID, jobID); err != nil {
		return fail(c, err)
	}
	return c.JSON(fiber.Map{"declined": true})
}

// StartJob is the worker entering the hirer's start code on arrival
func (ctrl *InstantWorkController) StartJob(c *fiber.Ctx) error {
	candidateID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	var body gigCodeRequest
	if err := c.BodyParser(&body); err != nil {
		return fail(c, ErrWrongCode)
	}
	job, err := ctrl.service.StartGig(c.Context(), candidateID, jobID, body.Code)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(job)
}

// cashConfirmRequest is the worker's answer after a cash kaam: {"received": true} or false
type cashConfirmRequest struct {
	Received *bool `json:"received"`
}

// ConfirmCash is the worker saying whether they got the cash for a finished cash kaam
func (ctrl *InstantWorkController) ConfirmCash(c *fiber.Ctx) error {
	candidateID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	var body cashConfirmRequest
	if err := c.BodyParser(&body); err != nil || body.Received == nil {
		return fail(c, invalid("send received: true or false"))
	}
	job, err := ctrl.service.ConfirmCash(c.Context(), candidateID, jobID, *body.Received)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(job)
}

// BookAgain is the hirer repeating a past booking (no body). The worker of the old booking is
// offered it first; answers like POST /dispatch.
func (ctrl *InstantWorkController) BookAgain(c *fiber.Ctx) error {
	recruiterID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	job, err := ctrl.service.BookAgain(c.Context(), recruiterID, jobID)
	if err != nil {
		return fail(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(job)
}

// MarkArrived is the worker tapping "I've arrived" at the address (no body). The booking stays
// ACCEPTED; a second tap returns it unchanged.
func (ctrl *InstantWorkController) MarkArrived(c *fiber.Ctx) error {
	candidateID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	var gps ArrivalGPS
	if len(c.Body()) > 0 {
		// A body without a JSON content type (old apps) is an arrival without GPS, never an error:
		// those apps must keep working. JSON that doesn't parse is the app's mistake: say so.
		if err := c.BodyParser(&gps); err != nil {
			if strings.Contains(strings.ToLower(c.Get(fiber.HeaderContentType)), "json") {
				return fail(c, ErrInvalidLocation)
			}
			gps = ArrivalGPS{}
		}
	}
	job, err := ctrl.service.MarkArrived(c.Context(), candidateID, jobID, &gps)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(job)
}

// WithdrawJob is the worker cancelling a booking they accepted, before the start code (no body).
// The booking goes back into the search; the worker's pass credit isn't returned.
func (ctrl *InstantWorkController) WithdrawJob(c *fiber.Ctx) error {
	candidateID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	job, err := ctrl.service.WithdrawJob(c.Context(), candidateID, jobID)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(job)
}

// FinishJob is the hirer ending a started gig from their side; it bills and pays like the end code
func (ctrl *InstantWorkController) FinishJob(c *fiber.Ctx) error {
	recruiterID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	job, err := ctrl.service.FinishSpotJob(c.Context(), recruiterID, jobID)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(job)
}

// RateJob is the hirer rating the worker, 1 to 5 stars, once the gig is finished
func (ctrl *InstantWorkController) RateJob(c *fiber.Ctx) error {
	recruiterID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	var body rateGigRequest
	if err := c.BodyParser(&body); err != nil {
		return fail(c, ErrRatingInvalid)
	}
	job, err := ctrl.service.RateGig(c.Context(), recruiterID, jobID, body.Rating, body.Comment)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(job)
}

// GetScheduledBookings lists the hirer's bookings for later that haven't started their search,
// soonest first (G8)
func (ctrl *InstantWorkController) GetScheduledBookings(c *fiber.Ctx) error {
	recruiterID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobs, err := ctrl.service.ScheduledBookings(c.Context(), recruiterID)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(fiber.Map{"items": jobs})
}

// groupFrom reads the hirer and the booking-group id for the group routes
func groupFrom(c *fiber.Ctx) (primitive.ObjectID, primitive.ObjectID, error) {
	recruiterID, err := parseUserID(c)
	if err != nil {
		return recruiterID, primitive.NilObjectID, err
	}
	groupID, err := primitive.ObjectIDFromHex(c.Params("id"))
	if err != nil {
		return recruiterID, groupID, ErrGroupNotFound
	}
	return recruiterID, groupID, nil
}

// GetGroup is the hirer's booking for several workers (G10): every worker's part, and how many are found
func (ctrl *InstantWorkController) GetGroup(c *fiber.Ctx) error {
	recruiterID, groupID, err := groupFrom(c)
	if err != nil {
		if errors.Is(err, ErrGroupNotFound) {
			return fail(c, err)
		}
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	g, err := ctrl.service.GetGroup(c.Context(), recruiterID, groupID)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(g)
}

// CancelGroup calls off the hirer's whole booking for several workers; parts already started carry on
func (ctrl *InstantWorkController) CancelGroup(c *fiber.Ctx) error {
	recruiterID, groupID, err := groupFrom(c)
	if err != nil {
		if errors.Is(err, ErrGroupNotFound) {
			return fail(c, err)
		}
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	g, err := ctrl.service.CancelGroup(c.Context(), recruiterID, groupID)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(g)
}
