package instant_work

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log"
	"math"
	"strings"
	"time"

	"km-backend/internal/common/apperr"
	"km-backend/internal/database"
	"km-backend/internal/features/notification"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Safety (gap G13). During a live booking the hirer or the worker can press SOS: the alert is
// saved with where they are and support gets an email at once; the app shows support's phone and
// 112. Either side can also report a problem with a booking (not payment: those stay wallet
// disputes) up to 7 days after it ends. Support follows up on both by hand.

const (
	sosMinGap        = 2 * time.Minute    // one SOS per person per booking this often
	reportWindow     = 7 * 24 * time.Hour // a booking can be reported this long after it ends
	sosNoteMax       = 500
	reportDetailsMax = 1000
	emergencyNumber  = "112"
)

// Report reasons the app offers
var reportReasons = map[string]string{
	"worker_no_show": "Worker did not come",
	"late":           "Late",
	"behaviour":      "Bad behaviour",
	"damage":         "Damage",
	"safety":         "Safety",
	"quality":        "Poor quality of work",
	"other":          "Other",
}

var (
	ErrSOSNotLive        = apperr.New("SOS_BOOKING_NOT_LIVE", "SOS works only while the booking is on. Call 112 in an emergency.")
	ErrSOSTooSoon        = apperr.New("SOS_TOO_SOON", "your SOS was already sent, support is on it. Call 112 in an emergency.")
	ErrSOSBadInput       = apperr.New("SOS_INVALID", "the location or note is not valid")
	ErrReportInvalid     = apperr.New("REPORT_INVALID", "choose a reason and keep the details under 1000 characters")
	ErrReportTooLate     = apperr.New("REPORT_WINDOW_CLOSED", "a booking can be reported up to 7 days after it ends")
	ErrReportAlreadyOpen = apperr.New("REPORT_ALREADY_OPEN", "you already reported this booking, support will get back to you")
)

// supportMailer is the part of the mailer support alerts use
type supportMailer interface {
	SendRaw(to, subject, htmlBody string) error
}

// SOSRequest is the body of POST /jobs/:id/sos. The location is optional: an SOS without GPS is
// still saved and sent.
type SOSRequest struct {
	Lat  *float64 `json:"lat"`
	Lng  *float64 `json:"lng"`
	Note string   `json:"note"`
}

// SOSAlert is one saved SOS
type SOSAlert struct {
	ID        primitive.ObjectID
	JobID     primitive.ObjectID
	UserID    primitive.ObjectID
	Role      string
	Lat, Lng  *float64
	Note      string
	CreatedAt time.Time
}

// SOSResponse is the answer to an SOS: what the app shows next
type SOSResponse struct {
	ID              primitive.ObjectID `json:"id"`
	Status          string             `json:"status"` // open
	CreatedAt       time.Time          `json:"created_at"`
	SupportPhone    string             `json:"support_phone,omitempty"` // empty until SUPPORT_PHONE is set
	EmergencyNumber string             `json:"emergency_number"`        // 112
	Message         string             `json:"message"`
}

// bookingRole is "hirer" or "worker" for the two people on a booking. Anyone else gets
// ErrJobNotFound, the same as for an id that doesn't exist.
func (s *InstantWorkServiceImpl) bookingRole(ctx context.Context, userID, jobID primitive.ObjectID) (*InstantJob, string, error) {
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, "", err
	}
	switch {
	case job == nil:
		return nil, "", ErrJobNotFound
	case job.RecruiterID == userID:
		return job, "hirer", nil
	case job.CandidateID != nil && *job.CandidateID == userID:
		return job, "worker", nil
	}
	return nil, "", ErrJobNotFound
}

func validCoord(v *float64, limit float64) bool {
	return v == nil || (!math.IsNaN(*v) && math.Abs(*v) <= limit)
}

// SendSOS saves an SOS from the hirer or the worker on a live booking and alerts support
func (s *InstantWorkServiceImpl) SendSOS(ctx context.Context, userID, jobID primitive.ObjectID, req SOSRequest) (*SOSResponse, error) {
	job, role, err := s.bookingRole(ctx, userID, jobID)
	if err != nil {
		return nil, err
	}
	if job.Status != JobStatusAccepted && job.Status != JobStatusInProgress {
		return nil, ErrSOSNotLive
	}
	req.Note = strings.TrimSpace(req.Note)
	if !validCoord(req.Lat, 90) || !validCoord(req.Lng, 180) || (req.Lat == nil) != (req.Lng == nil) || len([]rune(req.Note)) > sosNoteMax {
		return nil, ErrSOSBadInput
	}
	alert := &SOSAlert{ID: primitive.NewObjectID(), JobID: jobID, UserID: userID, Role: role, Lat: req.Lat, Lng: req.Lng, Note: req.Note}
	saved, err := s.repo.InsertSOS(ctx, alert, sosMinGap)
	if err != nil {
		return nil, err
	}
	if !saved {
		return nil, ErrSOSTooSoon
	}
	go s.mailSupport(sosEmail(job, alert))
	// The person who pressed it sees it went through, even with the app closed
	s.notifyText("sos_received", nil, notification.CreateNotificationRequest{
		UserID:   userID,
		Link:     "/instant-milega",
		Metadata: map[string]interface{}{"job_id": jobID.Hex(), "sos_id": alert.ID.Hex()},
	})

	phone := ""
	if s.cfg != nil {
		phone = s.cfg.SupportPhone
	}
	msg := "Support has been alerted and will call you. In danger? Call 112 now."
	return &SOSResponse{ID: alert.ID, Status: "open", CreatedAt: alert.CreatedAt, SupportPhone: phone, EmergencyNumber: emergencyNumber, Message: msg}, nil
}

// ReportRequest is the body of POST /jobs/:id/report
type ReportRequest struct {
	Reason  string `json:"reason"`
	Details string `json:"details"`
}

// BookingReport is one problem report about a booking
type BookingReport struct {
	ID         primitive.ObjectID `json:"id"`
	JobID      primitive.ObjectID `json:"job_id"`
	UserID     primitive.ObjectID `json:"-"`
	Role       string             `json:"role"`   // hirer or worker
	Reason     string             `json:"reason"` // one of reportReasons
	Details    string             `json:"details"`
	Status     string             `json:"status"` // open or resolved
	CreatedAt  time.Time          `json:"created_at"`
	ResolvedAt *time.Time         `json:"resolved_at,omitempty"`
}

// ReportPage is one page of the user's reports, newest first. Pass next_before as ?before= to
// get the next page.
type ReportPage struct {
	Reports    []BookingReport `json:"reports"`
	NextBefore string          `json:"next_before,omitempty"`
}

// ReportProblem saves a report about a booking from its hirer or its worker and alerts support
func (s *InstantWorkServiceImpl) ReportProblem(ctx context.Context, userID, jobID primitive.ObjectID, req ReportRequest) (*BookingReport, error) {
	req.Details = strings.TrimSpace(req.Details)
	if _, ok := reportReasons[req.Reason]; !ok || len([]rune(req.Details)) > reportDetailsMax || (req.Reason == "other" && req.Details == "") {
		return nil, ErrReportInvalid
	}
	job, role, err := s.bookingRole(ctx, userID, jobID)
	if err != nil {
		return nil, err
	}
	if ended := bookingEndedAt(job); ended != nil && time.Since(*ended) > reportWindow {
		return nil, ErrReportTooLate
	}
	rep := &BookingReport{ID: primitive.NewObjectID(), JobID: jobID, UserID: userID, Role: role, Reason: req.Reason, Details: req.Details, Status: "open"}
	if err := s.repo.InsertReport(ctx, rep); err != nil {
		return nil, err
	}
	go s.mailSupport(reportEmail(job, rep))
	return rep, nil
}

// bookingEndedAt is when the booking ended, or nil while it is still on (or waiting to start)
func bookingEndedAt(job *InstantJob) *time.Time {
	switch job.Status {
	case JobStatusCompleted, JobStatusClosed:
		var last *time.Time
		for _, t := range []*time.Time{job.EndedAt, job.CompletedAt, job.ClosedAt} {
			if t != nil && (last == nil || t.After(*last)) {
				last = t
			}
		}
		if last == nil {
			last = &job.UpdatedAt
		}
		return last
	case JobStatusCancelled:
		if job.CancelledAt != nil {
			return job.CancelledAt
		}
		return &job.UpdatedAt
	case JobStatusExpired:
		return &job.ExpiresAt
	}
	return nil
}

// MyReports lists the user's reports, newest first
func (s *InstantWorkServiceImpl) MyReports(ctx context.Context, userID primitive.ObjectID, before *primitive.ObjectID, limit int) (*ReportPage, error) {
	limit = historyLimit(limit)
	reports, err := s.repo.ListReports(ctx, userID, before, limit+1)
	if err != nil {
		return nil, err
	}
	page := &ReportPage{Reports: reports}
	if len(reports) > limit {
		page.Reports = reports[:limit]
		page.NextBefore = reports[limit-1].ID.Hex()
	}
	if page.Reports == nil {
		page.Reports = []BookingReport{}
	}
	return page, nil
}

// --- support email ---

type supportEmail struct{ subject, body string }

func (s *InstantWorkServiceImpl) mailSupport(m supportEmail) {
	if s.mailer == nil || s.cfg == nil || s.cfg.SupportAlertEmail == "" {
		return
	}
	if err := s.mailer.SendRaw(s.cfg.SupportAlertEmail, m.subject, m.body); err != nil {
		log.Printf("[instant_work] support alert email failed: %v", err)
	}
}

// bookingPeople is the booking's two people, for support to call
func bookingPeople(job *InstantJob) [][2]string {
	return [][2]string{
		{"Booking", job.ID.Hex()},
		{"Status", string(job.Status)},
		{"Address", job.Address},
		{"Hirer", strings.TrimSpace(job.RecruiterName + " " + job.RecruiterMobile)},
		{"Worker", strings.TrimSpace(job.CandidateName + " " + job.CandidateMobile)},
	}
}

func emailTable(title string, rows [][2]string) string {
	var b strings.Builder
	b.WriteString("<h2>" + html.EscapeString(title) + "</h2><table cellpadding=\"6\">")
	for _, r := range rows {
		b.WriteString("<tr><td><b>" + html.EscapeString(r[0]) + "</b></td><td>" + r[1] + "</td></tr>")
	}
	b.WriteString("</table>")
	return b.String()
}

func escapedRows(rows [][2]string) [][2]string {
	for i := range rows {
		rows[i][1] = html.EscapeString(rows[i][1])
	}
	return rows
}

func sosEmail(job *InstantJob, a *SOSAlert) supportEmail {
	rows := escapedRows(append([][2]string{{"From", a.Role}}, bookingPeople(job)...))
	where := "no location sent"
	if a.Lat != nil && a.Lng != nil {
		ll := fmt.Sprintf("%.6g,%.6g", *a.Lat, *a.Lng)
		where = fmt.Sprintf(`<a href="https://www.google.com/maps?q=%s">%s</a>`, ll, ll)
	}
	rows = append(rows, [2]string{"Location", where}, [2]string{"Note", html.EscapeString(a.Note)},
		[2]string{"Sent at", a.CreatedAt.In(indiaTime).Format("02 Jan 2006, 03:04:05 PM IST")})
	return supportEmail{
		subject: "[KaamMilega SOS] Booking " + job.ID.Hex() + " (" + a.Role + ")",
		body:    emailTable("SOS from the "+a.Role+": call them now", rows),
	}
}

// --- storage ---

// InsertSOS saves the alert unless the same person sent one on the same booking less than minGap
// ago (then it returns false). Two taps at the very same instant can both get through; a double
// SOS is harmless.
func (r *InstantWorkRepositoryImpl) InsertSOS(ctx context.Context, a *SOSAlert, minGap time.Duration) (bool, error) {
	var rows []struct{ CreatedAt time.Time }
	err := r.conn(ctx).Raw(`INSERT INTO instant_sos_alerts (id, job_id, user_id, role, lat, lng, note)
		SELECT ?, ?, ?, ?, ?, ?, ?
		WHERE NOT EXISTS (SELECT 1 FROM instant_sos_alerts
			WHERE job_id = ? AND user_id = ? AND created_at > now() - make_interval(secs => ?))
		RETURNING created_at`,
		a.ID.Hex(), a.JobID.Hex(), a.UserID.Hex(), a.Role, a.Lat, a.Lng, a.Note,
		a.JobID.Hex(), a.UserID.Hex(), minGap.Seconds()).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return false, err
	}
	a.CreatedAt = rows[0].CreatedAt
	return true, nil
}

// InsertReport saves a report; ErrReportAlreadyOpen when the person has an open one on the booking
func (r *InstantWorkRepositoryImpl) InsertReport(ctx context.Context, rep *BookingReport) error {
	var rows []struct{ CreatedAt time.Time }
	err := r.conn(ctx).Raw(`INSERT INTO instant_booking_reports (id, job_id, user_id, role, reason, details)
		VALUES (?, ?, ?, ?, ?, ?) RETURNING created_at`,
		rep.ID.Hex(), rep.JobID.Hex(), rep.UserID.Hex(), rep.Role, rep.Reason, rep.Details).Scan(&rows).Error
	if database.PgErrCode(err) == database.PgUniqueViolation {
		return ErrReportAlreadyOpen
	}
	if err != nil {
		return err
	}
	if len(rows) > 0 {
		rep.CreatedAt = rows[0].CreatedAt
	}
	return nil
}

// ListReports returns up to limit of the user's reports, newest first, older than before
func (r *InstantWorkRepositoryImpl) ListReports(ctx context.Context, userID primitive.ObjectID, before *primitive.ObjectID, limit int) ([]BookingReport, error) {
	q := `SELECT id, job_id, role, reason, details, status, created_at, resolved_at FROM instant_booking_reports WHERE user_id = ?`
	args := []interface{}{userID.Hex()}
	if before != nil {
		q += ` AND id < ?`
		args = append(args, before.Hex())
	}
	var rows []struct {
		ID, JobID, Role, Reason, Details, Status string
		CreatedAt                                time.Time
		ResolvedAt                               *time.Time
	}
	if err := r.conn(ctx).Raw(q+` ORDER BY id DESC LIMIT ?`, append(args, limit)...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]BookingReport, 0, len(rows))
	for _, x := range rows {
		out = append(out, BookingReport{ID: database.OID(x.ID), JobID: database.OID(x.JobID), UserID: userID, Role: x.Role,
			Reason: x.Reason, Details: x.Details, Status: x.Status, CreatedAt: x.CreatedAt, ResolvedAt: x.ResolvedAt})
	}
	return out, nil
}

// --- HTTP ---

// failSafety answers the safety errors that need a status fail() doesn't pick
func failSafety(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, ErrSOSTooSoon):
		return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{"error": err.Error(), "code": apperr.CodeOf(err), "retry_after_seconds": int(sosMinGap.Seconds())})
	case errors.Is(err, ErrSOSNotLive), errors.Is(err, ErrReportTooLate), errors.Is(err, ErrReportAlreadyOpen):
		return c.Status(fiber.StatusConflict).JSON(apperr.Body(err))
	}
	return fail(c, err)
}

// SendSOS godoc
// @Summary SOS during a live booking (hirer or worker)
// @Description Saves the alert with the location and emails support. The answer carries support's phone (when set) and 112 for the app to show. Location is optional. One SOS per person per booking every 2 minutes.
// @Tags Instant Work
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Booking id"
// @Param body body SOSRequest true "lat, lng, note (optional, up to 500 characters)"
// @Success 201 {object} SOSResponse
// @Failure 400 {object} map[string]string "SOS_INVALID"
// @Failure 404 {object} map[string]string "not the hirer or worker on this booking"
// @Failure 409 {object} map[string]string "SOS_BOOKING_NOT_LIVE"
// @Failure 429 {object} map[string]string "SOS_TOO_SOON (retry_after_seconds)"
// @Router /api/instant-work/jobs/{id}/sos [post]
func (ctrl *InstantWorkController) SendSOS(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	var req SOSRequest
	if err := c.BodyParser(&req); err != nil {
		return fail(c, ErrSOSBadInput)
	}
	resp, err := ctrl.service.SendSOS(c.Context(), userID, jobID, req)
	if err != nil {
		return failSafety(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(resp)
}

func reportEmail(job *InstantJob, r *BookingReport) supportEmail {
	rows := escapedRows(append([][2]string{{"From", r.Role}, {"Reason", reportReasons[r.Reason]}, {"Details", r.Details}}, bookingPeople(job)...))
	rows = append(rows, [2]string{"Report id", r.ID.Hex()})
	return supportEmail{
		subject: "[KaamMilega] Booking report: " + reportReasons[r.Reason] + " (" + r.Role + ")",
		body:    emailTable("Problem reported by the "+r.Role, rows),
	}
}

// ReportProblem godoc
// @Summary Report a problem with a booking (hirer or worker)
// @Description Not for payment problems: those go to POST /api/wallet/disputes. Any status, up to 7 days after the booking ends. Support gets an email. One open report per person per booking.
// @Tags Instant Work
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Booking id"
// @Param body body ReportRequest true "reason: worker_no_show|late|behaviour|damage|safety|quality|other; details (needed for other, up to 1000 characters)"
// @Success 201 {object} BookingReport
// @Failure 400 {object} map[string]string "REPORT_INVALID"
// @Failure 404 {object} map[string]string "not the hirer or worker on this booking"
// @Failure 409 {object} map[string]string "REPORT_ALREADY_OPEN, REPORT_WINDOW_CLOSED"
// @Router /api/instant-work/jobs/{id}/report [post]
func (ctrl *InstantWorkController) ReportProblem(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	var req ReportRequest
	if err := c.BodyParser(&req); err != nil {
		return fail(c, ErrReportInvalid)
	}
	resp, err := ctrl.service.ReportProblem(c.Context(), userID, jobID, req)
	if err != nil {
		return failSafety(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(resp)
}

// MyReports godoc
// @Summary My booking reports, newest first
// @Description ?limit= (1-50, default 20), ?before= the next_before of the last page
// @Tags Instant Work
// @Security BearerAuth
// @Produce json
// @Success 200 {object} ReportPage
// @Router /api/instant-work/my/reports [get]
func (ctrl *InstantWorkController) MyReports(c *fiber.Ctx) error {
	return listPage(c, ctrl.service.MyReports)
}
