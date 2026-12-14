package instant_work

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"km-backend/internal/common/apperr"
	"km-backend/internal/common/money"
	"km-backend/internal/config"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// The bill for a finished, paid booking ("Download bill"): one PDF page for the hirer or the
// worker on it. What it says is worked out here as plain text (buildReceipt); receipt_pdf.go
// draws it. It never shows the house address, only the service area.

// receiptSupportLine is the help line at the foot of the bill
func receiptSupportLine(email string) string {
	return "Questions about this booking? Write to " + email + " with the receipt number."
}

// receiptSide is whose copy it is: the hirer's bill or the worker's earnings statement
type receiptSide int

const (
	receiptHirer receiptSide = iota
	receiptWorker
)

type receiptRow struct{ Label, Value string }

// receipt is everything the PDF shows, already worded
type receipt struct {
	Number     string
	Title      string
	Rows       []receiptRow
	TotalLabel string
	Total      string
	Support    string
}

// receiptNumber is fixed per booking: KM- and the last 8 characters of its id
func receiptNumber(id primitive.ObjectID) string {
	hex := id.Hex()
	return "KM-" + strings.ToUpper(hex[len(hex)-8:])
}

// receiptTime is a time as India reads it: 14 Dec 2026, 9:50 am
func receiptTime(t time.Time) string {
	return t.In(indiaTime).Format("2 Jan 2006, 3:04 pm")
}

// durationText is minutes as "1 h 15 min", "1 h" or "20 min"
func durationText(minutes int) string {
	h, m := minutes/60, minutes%60
	switch {
	case h == 0:
		return fmt.Sprintf("%d min", m)
	case m == 0:
		return fmt.Sprintf("%d h", h)
	}
	return fmt.Sprintf("%d h %d min", h, m)
}

// buildReceipt words the bill. service is the service's name and area the service area's name
// ("" leaves the row out).
func buildReceipt(job *InstantJob, side receiptSide, service, area string) receipt {
	r := receipt{Number: receiptNumber(job.ID), Title: "Booking receipt", TotalLabel: "Total paid", Support: receiptSupportLine(config.DefaultSupportEmail)}
	if side == receiptWorker {
		r.Title, r.TotalLabel = "Earnings receipt", "Your earnings"
	}
	add := func(label, value string) { r.Rows = append(r.Rows, receiptRow{label, value}) }

	add("Receipt no.", r.Number)
	add("Booked on", receiptTime(job.CreatedAt))
	add("Service", service)
	if area != "" {
		add("Area", area)
	}
	add("Worker", firstName(job.CandidateName))
	if side == receiptHirer {
		add("Booked by", job.RecruiterName)
	} else {
		add("Customer", firstName(job.RecruiterName))
	}
	if job.StartedAt != nil && job.EndedAt != nil {
		worked := int(math.Round(job.EndedAt.Sub(*job.StartedAt).Minutes()))
		add("Started", receiptTime(*job.StartedAt))
		add("Ended", receiptTime(*job.EndedAt))
		add("Time worked", durationText(worked))
		billed := durationText(job.BilledMinutes)
		if job.BilledMinutes == minBilledMinutes && worked < minBilledMinutes {
			billed += " (minimum)"
		}
		add("Time billed", billed)
	}
	if job.RateType == "flat" {
		add("Rate", "Flat "+money.INR(money.ToPaise(job.PayRate)))
	} else {
		add("Rate", money.INR(money.ToPaise(job.PayRate))+" per hour")
	}
	if job.PaymentMethod == PaymentCash {
		add("Payment method", "Cash")
	} else {
		add("Payment method", "Kaam Milega wallet")
	}
	r.Total = money.INR(job.AmountPaise)
	return r
}

// ErrReceiptNotReady: the booking isn't finished and paid yet (or the worker said the cash never came)
var ErrReceiptNotReady = apperr.New("INSTANT_RECEIPT_NOT_READY", "the bill is ready once the booking is finished and paid")

// ReceiptFile is the bill as a file to download
type ReceiptFile struct {
	Name string
	PDF  []byte
}

// receiptReady: finished and paid. Cash the worker reported as not received isn't paid.
func receiptReady(job *InstantJob) bool {
	if job.PaidAt == nil || (job.Status != JobStatusClosed && job.Status != JobStatusCompleted) {
		return false
	}
	return !(job.PaymentMethod == PaymentCash && job.CashStatus == CashNotPaid)
}

// BookingReceipt is the bill for the hirer or the worker on a booking. Anyone else gets
// ErrJobNotFound, the same as for an id that doesn't exist.
func (s *InstantWorkServiceImpl) BookingReceipt(ctx context.Context, userID, jobID primitive.ObjectID) (*ReceiptFile, error) {
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, ErrJobNotFound
	}
	side := receiptHirer
	switch {
	case job.RecruiterID == userID:
	case job.CandidateID != nil && *job.CandidateID == userID:
		side = receiptWorker
	default:
		return nil, ErrJobNotFound
	}
	if !receiptReady(job) {
		return nil, ErrReceiptNotReady
	}
	return s.receiptFile(ctx, job, side)
}

// receiptFile is one side's bill as a PDF file (the download and the bill email)
func (s *InstantWorkServiceImpl) receiptFile(ctx context.Context, job *InstantJob, side receiptSide) (*ReceiptFile, error) {
	r := buildReceipt(job, side, s.skillLabel(ctx, job.Skill), s.areaName(ctx, job))
	r.Support = receiptSupportLine(s.cfg.Support())
	pdf, err := renderReceiptPDF(r)
	if err != nil {
		return nil, err
	}
	return &ReceiptFile{Name: "KaamMilega-booking-" + strings.TrimPrefix(r.Number, "KM-") + ".pdf", PDF: pdf}, nil
}

// areaName is the name of the service area the booking is in, or "" when none fits. The bill
// shows this instead of the address, which can be a house address.
func (s *InstantWorkServiceImpl) areaName(ctx context.Context, job *InstantJob) string {
	if len(job.Location.Coordinates) != 2 {
		return ""
	}
	areas, err := s.repo.ListServiceAreas(ctx)
	if err != nil {
		return ""
	}
	lng, lat := job.Location.Coordinates[0], job.Location.Coordinates[1]
	for _, a := range areas {
		if distanceKm(lat, lng, a.Lat, a.Lng) <= a.RadiusKm {
			return a.Name
		}
	}
	return ""
}

// DownloadReceipt godoc
// @Summary Download a paid booking's bill as a PDF
// @Description For the hirer (booking receipt) or the worker (earnings receipt) on the booking, once it is paid.
// @Tags Instant Work
// @Security BearerAuth
// @Produce application/pdf
// @Param id path string true "Booking id"
// @Success 200 {file} file "KaamMilega-booking-<receipt no>.pdf"
// @Failure 404 {object} map[string]string "INSTANT_JOB_NOT_FOUND"
// @Failure 409 {object} map[string]string "INSTANT_RECEIPT_NOT_READY"
// @Router /api/instant-work/jobs/{id}/receipt [get]
func (ctrl *InstantWorkController) DownloadReceipt(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	f, err := ctrl.service.BookingReceipt(c.Context(), userID, jobID)
	if errors.Is(err, ErrReceiptNotReady) {
		return c.Status(fiber.StatusConflict).JSON(apperr.Body(err))
	}
	if err != nil {
		return fail(c, err)
	}
	c.Set(fiber.HeaderContentType, "application/pdf")
	c.Set(fiber.HeaderContentDisposition, `attachment; filename="`+f.Name+`"`)
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	return c.Send(f.PDF)
}
