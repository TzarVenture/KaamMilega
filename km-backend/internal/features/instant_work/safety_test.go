package instant_work

import (
	"errors"
	"strings"
	"testing"
	"time"

	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type sentMail struct{ to, subject, body string }

// fakeMailer records the emails support would get
type fakeMailer struct {
	notification.Mailer
	sent chan sentMail
}

func (m *fakeMailer) SendRaw(to, subject, body string) error {
	m.sent <- sentMail{to, subject, body}
	return nil
}

// withSupportMail makes support alerts go to a fake inbox
func (e *env) withSupportMail(t *testing.T) *fakeMailer {
	t.Helper()
	m := &fakeMailer{sent: make(chan sentMail, 10)}
	e.svc.mailer = m
	e.svc.cfg.SupportAlertEmail = "support@example.com"
	e.svc.cfg.SupportPhone = "+91 90000 00000"
	return m
}

func (m *fakeMailer) next(t *testing.T) sentMail {
	t.Helper()
	select {
	case got := <-m.sent:
		return got
	case <-time.After(3 * time.Second):
		t.Fatal("no email reached support")
		return sentMail{}
	}
}

// acceptedBooking is a booking a worker has accepted (live, not started)
func (e *env) acceptedBooking(t *testing.T) (job *InstantJob, hirer, worker primitive.ObjectID) {
	t.Helper()
	worker = primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)
	hirer = primitive.NewObjectID()
	job, err := e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{Skill: "house_cleaning", Lat: 19.07, Lng: 72.87, Address: "Andheri East", PaymentMethod: PaymentCash})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	return job, hirer, worker
}

func ptr(f float64) *float64 { return &f }

// The hirer presses SOS on a live booking: the alert is saved with the location, support gets an
// email with a map link, and the app gets support's phone and 112 to show
func TestHirerSendsSOS(t *testing.T) {
	e := setup(t)
	inbox := e.withSupportMail(t)
	job, hirer, _ := e.acceptedBooking(t)

	got, err := e.svc.SendSOS(e.ctx, hirer, job.ID, SOSRequest{Lat: ptr(19.0761), Lng: ptr(72.8775), Note: "worker is <shouting>"})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID.IsZero() || got.Status != "open" || got.SupportPhone != "+91 90000 00000" || got.EmergencyNumber != "112" {
		t.Fatalf("answer %+v", got)
	}
	mail := inbox.next(t)
	if mail.to != "support@example.com" || !strings.Contains(mail.subject, "SOS") {
		t.Fatalf("mail to %q subject %q", mail.to, mail.subject)
	}
	for _, want := range []string{job.ID.Hex(), "hirer", "19.0761,72.8775", "&lt;shouting&gt;"} {
		if !strings.Contains(mail.body, want) {
			t.Errorf("email is missing %q", want)
		}
	}
}

// Only the two people on a live booking can press SOS, once every 2 minutes each; someone else
// gets not-found, a booking that is not on yet (or over) is refused, and a bad location too
func TestSOSRules(t *testing.T) {
	e := setup(t)
	job, hirer, worker := e.acceptedBooking(t)

	if _, err := e.svc.SendSOS(e.ctx, primitive.NewObjectID(), job.ID, SOSRequest{}); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("stranger: %v", err)
	}
	if _, err := e.svc.SendSOS(e.ctx, worker, job.ID, SOSRequest{Lat: ptr(91), Lng: ptr(72.8)}); !errors.Is(err, ErrSOSBadInput) {
		t.Fatalf("bad latitude: %v", err)
	}
	if _, err := e.svc.SendSOS(e.ctx, worker, job.ID, SOSRequest{Lat: ptr(19)}); !errors.Is(err, ErrSOSBadInput) {
		t.Fatalf("latitude without longitude: %v", err)
	}
	// No GPS is still an SOS; support email is off when no address is set
	got, err := e.svc.SendSOS(e.ctx, worker, job.ID, SOSRequest{})
	if err != nil || got.SupportPhone != "" || got.EmergencyNumber != "112" {
		t.Fatalf("worker without location: %v %+v", err, got)
	}
	if _, err := e.svc.SendSOS(e.ctx, worker, job.ID, SOSRequest{}); !errors.Is(err, ErrSOSTooSoon) {
		t.Fatalf("second SOS at once: %v", err)
	}
	if _, err := e.svc.SendSOS(e.ctx, hirer, job.ID, SOSRequest{}); err != nil {
		t.Fatalf("the other side is not limited by it: %v", err)
	}
	// Two minutes later the worker can send again
	e.exec(t, `UPDATE instant_sos_alerts SET created_at = now() - interval '121 seconds' WHERE user_id = ?`, worker.Hex())
	if _, err := e.svc.SendSOS(e.ctx, worker, job.ID, SOSRequest{}); err != nil {
		t.Fatalf("after 2 minutes: %v", err)
	}

	waiting, err := e.svc.CreateSpotJob(e.ctx, primitive.NewObjectID(), CreateInstantJobRequest{Skill: "house_cleaning", Lat: 19.07, Lng: 72.87, Address: "Bandra", PaymentMethod: PaymentCash})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SendSOS(e.ctx, waiting.RecruiterID, waiting.ID, SOSRequest{}); !errors.Is(err, ErrSOSNotLive) {
		t.Fatalf("booking not accepted yet: %v", err)
	}
}

// Either side reports a problem: it is saved open, support gets an email, and the same person
// can't open a second one on the booking until support resolves the first
func TestReportProblem(t *testing.T) {
	e := setup(t)
	inbox := e.withSupportMail(t)
	job, hirer, worker := e.acceptedBooking(t)

	got, err := e.svc.ReportProblem(e.ctx, hirer, job.ID, ReportRequest{Reason: "late", Details: "  40 minutes late  "})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID.IsZero() || got.Status != "open" || got.Role != "hirer" || got.Reason != "late" || got.Details != "40 minutes late" || got.CreatedAt.IsZero() {
		t.Fatalf("report %+v", got)
	}
	mail := inbox.next(t)
	if !strings.Contains(mail.subject, "report") || !strings.Contains(mail.body, "Late") || !strings.Contains(mail.body, job.ID.Hex()) {
		t.Fatalf("email %q %q", mail.subject, mail.body)
	}
	if _, err := e.svc.ReportProblem(e.ctx, hirer, job.ID, ReportRequest{Reason: "behaviour"}); !errors.Is(err, ErrReportAlreadyOpen) {
		t.Fatalf("second open report: %v", err)
	}
	if _, err := e.svc.ReportProblem(e.ctx, worker, job.ID, ReportRequest{Reason: "behaviour", Details: "rude"}); err != nil {
		t.Fatalf("the worker reports too: %v", err)
	}
	e.exec(t, `UPDATE instant_booking_reports SET status = 'resolved', resolved_at = now() WHERE id = ?`, got.ID.Hex())
	if _, err := e.svc.ReportProblem(e.ctx, hirer, job.ID, ReportRequest{Reason: "quality"}); err != nil {
		t.Fatalf("after the first was resolved: %v", err)
	}

	if _, err := e.svc.ReportProblem(e.ctx, primitive.NewObjectID(), job.ID, ReportRequest{Reason: "late"}); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("stranger: %v", err)
	}
	for _, bad := range []ReportRequest{{Reason: "payment"}, {Reason: ""}, {Reason: "other"}, {Reason: "late", Details: strings.Repeat("x", 1001)}} {
		if _, err := e.svc.ReportProblem(e.ctx, worker, job.ID, bad); !errors.Is(err, ErrReportInvalid) {
			t.Fatalf("%q with %d characters: %v", bad.Reason, len(bad.Details), err)
		}
	}
}

// A booking can be reported up to 7 days after it ends, and the list shows the user's own
// reports, newest first, a page at a time
func TestReportWindowAndList(t *testing.T) {
	e := setup(t)
	old, hirer, _ := e.acceptedBooking(t)
	e.exec(t, `UPDATE instant_jobs SET status = 'CLOSED', closed_at = now() - interval '8 days' WHERE id = ?`, old.ID.Hex())
	if _, err := e.svc.ReportProblem(e.ctx, hirer, old.ID, ReportRequest{Reason: "damage", Details: "broken vase"}); !errors.Is(err, ErrReportTooLate) {
		t.Fatalf("8 days after: %v", err)
	}
	e.exec(t, `UPDATE instant_jobs SET closed_at = now() - interval '6 days 23 hours' WHERE id = ?`, old.ID.Hex())
	first, err := e.svc.ReportProblem(e.ctx, hirer, old.ID, ReportRequest{Reason: "damage", Details: "broken vase"})
	if err != nil {
		t.Fatalf("just inside 7 days: %v", err)
	}
	cancelled, _, _ := e.acceptedBooking(t)
	e.exec(t, `UPDATE instant_jobs SET status = 'CANCELLED', cancelled_at = now() - interval '1 day', recruiter_id = ? WHERE id = ?`, hirer.Hex(), cancelled.ID.Hex())
	second, err := e.svc.ReportProblem(e.ctx, hirer, cancelled.ID, ReportRequest{Reason: "worker_no_show"})
	if err != nil {
		t.Fatalf("cancelled yesterday: %v", err)
	}

	page, err := e.svc.MyReports(e.ctx, hirer, nil, 1)
	if err != nil || len(page.Reports) != 1 || page.Reports[0].ID != second.ID || page.NextBefore != second.ID.Hex() {
		t.Fatalf("first page: %v %+v", err, page)
	}
	page, err = e.svc.MyReports(e.ctx, hirer, &second.ID, 1)
	if err != nil || len(page.Reports) != 1 || page.Reports[0].ID != first.ID || page.Reports[0].Reason != "damage" || page.NextBefore != "" {
		t.Fatalf("second page: %v %+v", err, page)
	}
	if page, _ := e.svc.MyReports(e.ctx, primitive.NewObjectID(), nil, 0); page == nil || len(page.Reports) != 0 {
		t.Fatalf("someone with no reports: %+v", page)
	}
}
