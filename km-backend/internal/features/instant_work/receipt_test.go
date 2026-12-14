package instant_work

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"km-backend/internal/config"

	"github.com/gofiber/fiber/v2"
	"github.com/signintech/gopdf/fontmaker/core"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// paidJob is a finished wallet booking: 10:00 to 11:15 India time on 14 Dec 2026, billed 75 min
// at ₹149 an hour
func paidJob() *InstantJob {
	id, _ := primitive.ObjectIDFromHex("6750a1b2c3d4e5f6a7b8c9d0")
	worker := primitive.NewObjectID()
	created := time.Date(2026, 12, 14, 4, 20, 0, 0, time.UTC) // 9:50 am IST
	start := time.Date(2026, 12, 14, 4, 30, 0, 0, time.UTC)   // 10:00 am IST
	end := start.Add(75 * time.Minute)
	return &InstantJob{
		ID: id, RecruiterID: primitive.NewObjectID(), RecruiterName: "Anita Sharma",
		CandidateID: &worker, CandidateName: "Ramesh Kumar",
		Skill: "house_cleaning", Address: "Flat 402, Sunrise Towers, Andheri East",
		PayRate: 149, RateType: "hourly", Status: JobStatusClosed, PaymentMethod: PaymentWallet,
		CreatedAt: created, StartedAt: &start, EndedAt: &end, PaidAt: &end,
		BilledMinutes: 75, AmountPaise: 18625, Amount: 186.25,
	}
}

func receiptText(r receipt) string {
	var b strings.Builder
	b.WriteString(r.Title + "\n")
	for _, row := range r.Rows {
		b.WriteString(row.Label + ": " + row.Value + "\n")
	}
	b.WriteString(r.TotalLabel + ": " + r.Total + "\n" + r.Support)
	return b.String()
}

func row(t *testing.T, r receipt, label string) string {
	t.Helper()
	for _, rw := range r.Rows {
		if rw.Label == label {
			return rw.Value
		}
	}
	t.Fatalf("no %q row in:\n%s", label, receiptText(r))
	return ""
}

// The hirer's bill: number, when, what, where (the area, never the house address), who, the time,
// the rate, the total and how it was paid
func TestHirerReceiptContent(t *testing.T) {
	r := buildReceipt(paidJob(), receiptHirer, "House cleaning", "Mumbai")

	want := map[string]string{
		"Receipt no.":    "KM-A7B8C9D0",
		"Booked on":      "14 Dec 2026, 9:50 am",
		"Service":        "House cleaning",
		"Area":           "Mumbai",
		"Worker":         "Ramesh",
		"Booked by":      "Anita Sharma",
		"Started":        "14 Dec 2026, 10:00 am",
		"Ended":          "14 Dec 2026, 11:15 am",
		"Time worked":    "1 h 15 min",
		"Time billed":    "1 h 15 min",
		"Rate":           "₹149 per hour",
		"Payment method": "Kaam Milega wallet",
	}
	for label, value := range want {
		if got := row(t, r, label); got != value {
			t.Errorf("%s = %q, want %q", label, got, value)
		}
	}
	if r.TotalLabel != "Total paid" || r.Total != "₹186.25" {
		t.Errorf("total = %s %s, want Total paid ₹186.25", r.TotalLabel, r.Total)
	}
	if r.Title != "Booking receipt" || !strings.Contains(r.Support, "support@kaammilega.com") {
		t.Errorf("title %q support %q", r.Title, r.Support)
	}
	text := receiptText(r)
	if strings.Contains(text, "Flat 402") || strings.Contains(text, "Sunrise") {
		t.Errorf("the bill shows the house address:\n%s", text)
	}
	if strings.Contains(strings.ToLower(text), "gig") {
		t.Errorf("the bill says gig:\n%s", text)
	}
}

// The receipt number is fixed for a booking, so both copies and every download match
func TestReceiptNumberIsStable(t *testing.T) {
	job := paidJob()
	if got := receiptNumber(job.ID); got != "KM-A7B8C9D0" {
		t.Fatalf("receipt number = %q, want KM-A7B8C9D0", got)
	}
}

// The worker's copy is an earnings statement: their earnings, the hirer's first name only
func TestWorkerReceiptSaysEarnings(t *testing.T) {
	r := buildReceipt(paidJob(), receiptWorker, "House cleaning", "Mumbai")
	if r.Title != "Earnings receipt" || r.TotalLabel != "Your earnings" || r.Total != "₹186.25" {
		t.Fatalf("worker copy: %q, %s %s", r.Title, r.TotalLabel, r.Total)
	}
	if got := row(t, r, "Customer"); got != "Anita" {
		t.Fatalf("Customer = %q, want the first name Anita", got)
	}
	if got := row(t, r, "Worker"); got != "Ramesh" {
		t.Fatalf("Worker = %q", got)
	}
}

// Cash, a short kaam billed at the 1-hour minimum, and no area found: the row is left out
func TestCashReceiptShortKaam(t *testing.T) {
	job := paidJob()
	end := job.StartedAt.Add(20 * time.Minute)
	job.EndedAt, job.BilledMinutes, job.AmountPaise, job.PaymentMethod = &end, 60, 14900, PaymentCash
	r := buildReceipt(job, receiptHirer, "House cleaning", "")
	if got := row(t, r, "Time worked"); got != "20 min" {
		t.Errorf("Time worked = %q, want 20 min", got)
	}
	if got := row(t, r, "Time billed"); got != "1 h (minimum)" {
		t.Errorf("Time billed = %q, want 1 h (minimum)", got)
	}
	if got := row(t, r, "Payment method"); got != "Cash" {
		t.Errorf("Payment method = %q", got)
	}
	if r.Total != "₹149" {
		t.Errorf("total = %q", r.Total)
	}
	if strings.Contains(receiptText(r), "Area:") {
		t.Errorf("empty area shown:\n%s", receiptText(r))
	}
}

func TestDurationText(t *testing.T) {
	for minutes, want := range map[int]string{0: "0 min", 5: "5 min", 60: "1 h", 75: "1 h 15 min", 135: "2 h 15 min"} {
		if got := durationText(minutes); got != want {
			t.Errorf("durationText(%d) = %q, want %q", minutes, got, want)
		}
	}
}

// finishedJob runs a booking to its end with the codes: wallet bookings are paid from the hirer's
// wallet, cash ones close as paid by hand
func (e *env) finishedJob(t *testing.T, cash bool) (job *InstantJob, worker primitive.ObjectID) {
	t.Helper()
	worker = primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)
	if cash {
		job = e.cashJob(t)
	} else {
		job = e.openJob(t)
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	hired, _ := e.svc.GetActiveJobForRecruiter(e.ctx, job.RecruiterID)
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode); err != nil {
		t.Fatal(err)
	}
	hired, _ = e.svc.GetActiveJobForRecruiter(e.ctx, job.RecruiterID)
	done, err := e.svc.CompleteSpotJob(e.ctx, worker, job.ID, hired.Codes.EndCode)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != JobStatusClosed || done.PaidAt == nil {
		t.Fatalf("finished booking: status %s paid_at %v", done.Status, done.PaidAt)
	}
	return job, worker
}

func isPDF(t *testing.T, f *ReceiptFile) {
	t.Helper()
	if f == nil || !strings.HasPrefix(string(f.PDF), "%PDF") {
		t.Fatalf("not a PDF: %+v", f)
	}
}

// Only the hirer and the worker on a booking get its bill; anyone else, and an unknown id, get not found
func TestReceiptOnlyForItsTwoSides(t *testing.T) {
	e := setup(t)
	job, worker := e.finishedJob(t, false)

	for name, user := range map[string]primitive.ObjectID{"hirer": job.RecruiterID, "worker": worker} {
		f, err := e.svc.BookingReceipt(e.ctx, user, job.ID)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		isPDF(t, f)
		if want := "KaamMilega-booking-" + strings.TrimPrefix(receiptNumber(job.ID), "KM-") + ".pdf"; f.Name != want {
			t.Fatalf("%s: file name %q, want %q", name, f.Name, want)
		}
	}
	if _, err := e.svc.BookingReceipt(e.ctx, primitive.NewObjectID(), job.ID); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("stranger: err = %v, want ErrJobNotFound", err)
	}
	if _, err := e.svc.BookingReceipt(e.ctx, job.RecruiterID, primitive.NewObjectID()); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("unknown id: err = %v, want ErrJobNotFound", err)
	}
}

// A bill exists only once the booking is finished and paid
func TestReceiptOnlyWhenPaid(t *testing.T) {
	e := setup(t)
	notReady := func(name string, user, jobID primitive.ObjectID) {
		t.Helper()
		if _, err := e.svc.BookingReceipt(e.ctx, user, jobID); !errors.Is(err, ErrReceiptNotReady) {
			t.Fatalf("%s: err = %v, want ErrReceiptNotReady", name, err)
		}
	}

	accepted, worker := e.acceptedJob(t)
	notReady("worker on the way", accepted.RecruiterID, accepted.ID)
	notReady("worker on the way, worker's copy", worker, accepted.ID)

	// Finished but the hirer's payment hasn't gone through yet
	due, _ := e.finishedJob(t, false)
	e.exec(t, `UPDATE instant_jobs SET status = 'COMPLETED', paid_at = NULL, closed_at = NULL WHERE id = ?`, due.ID.Hex())
	notReady("payment due", due.RecruiterID, due.ID)

	// Cancelled after the worker accepted, with the fee
	cancelled, _ := e.acceptedJob(t)
	e.pastFreeWindow(t, cancelled)
	if _, err := e.svc.CancelSpotJob(e.ctx, cancelled.RecruiterID, cancelled.ID); err != nil {
		t.Fatal(err)
	}
	notReady("cancelled", cancelled.RecruiterID, cancelled.ID)

	// Cash the worker says they never got is not paid; once they get it, the bill is there
	cash, cashWorker := e.finishedJob(t, true)
	if _, err := e.svc.ConfirmCash(e.ctx, cashWorker, cash.ID, false); err != nil {
		t.Fatal(err)
	}
	notReady("cash not paid", cash.RecruiterID, cash.ID)
	if _, err := e.svc.ConfirmCash(e.ctx, cashWorker, cash.ID, true); err != nil {
		t.Fatal(err)
	}
	f, err := e.svc.BookingReceipt(e.ctx, cash.RecruiterID, cash.ID)
	if err != nil {
		t.Fatal(err)
	}
	isPDF(t, f)
}

// The built-in fonts draw ₹; a font without it would print nothing in its place
func TestReceiptFontsHaveRupeeSign(t *testing.T) {
	for name, data := range map[string][]byte{"regular": fontRegular, "bold": fontBold} {
		var p core.TTFParser
		if err := p.ParseByReader(bytes.NewReader(data)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, ok := p.Chars()[0x20B9]; !ok {
			t.Fatalf("%s font has no ₹", name)
		}
	}
}

// The route sends the PDF as a download, 409 before it's paid and 404 to anyone else
func TestReceiptRoute(t *testing.T) {
	e := setup(t)
	job, _ := e.finishedJob(t, false)
	open, _ := e.acceptedJob(t)

	ctrl := NewInstantWorkController(e.svc, &config.Config{}, nil)
	get := func(user primitive.ObjectID, jobID string) *http.Response {
		t.Helper()
		app := fiber.New()
		app.Get("/jobs/:id/receipt", func(c *fiber.Ctx) error {
			c.Locals("user_id", user.Hex())
			return ctrl.DownloadReceipt(c)
		})
		res, err := app.Test(httptest.NewRequest("GET", "/jobs/"+jobID+"/receipt", nil), 30_000)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	res := get(job.RecruiterID, job.ID.Hex())
	body, _ := io.ReadAll(res.Body)
	wantName := "KaamMilega-booking-" + strings.TrimPrefix(receiptNumber(job.ID), "KM-") + ".pdf"
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/pdf" ||
		res.Header.Get("Content-Disposition") != `attachment; filename="`+wantName+`"` || !bytes.HasPrefix(body, []byte("%PDF")) {
		t.Fatalf("download: %d %q %q %q", res.StatusCode, res.Header.Get("Content-Type"), res.Header.Get("Content-Disposition"), body[:min(len(body), 8)])
	}

	res = get(open.RecruiterID, open.ID.Hex())
	body, _ = io.ReadAll(res.Body)
	if res.StatusCode != 409 || !strings.Contains(string(body), "INSTANT_RECEIPT_NOT_READY") {
		t.Fatalf("not paid yet: %d %s", res.StatusCode, body)
	}
	for name, r := range map[string]*http.Response{
		"stranger": get(primitive.NewObjectID(), job.ID.Hex()),
		"bad id":   get(job.RecruiterID, "nope"),
	} {
		if r.StatusCode != 404 {
			t.Fatalf("%s: status %d, want 404", name, r.StatusCode)
		}
	}
}
