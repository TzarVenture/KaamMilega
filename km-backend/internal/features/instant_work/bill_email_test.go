package instant_work

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"km-backend/internal/features/notification"
	"km-backend/internal/features/user"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// billMail is one bill email the fake inbox got
type billMail struct {
	to, subject, body string
	files             []notification.Attachment
}

// billInbox is a fake mailer for bill emails. block holds every send until it is closed; fail
// makes sends fail.
type billInbox struct {
	notification.Mailer
	sent  chan billMail
	block chan struct{}
	mu    sync.Mutex
	fails int // sends that fail before they work again
}

func (m *billInbox) SendWithAttachments(to, subject, body string, files []notification.Attachment) error {
	if m.block != nil {
		<-m.block
	}
	m.mu.Lock()
	fail := m.fails > 0
	if fail {
		m.fails--
	}
	m.mu.Unlock()
	if fail {
		return errors.New("smtp down")
	}
	m.sent <- billMail{to, subject, body, files}
	return nil
}

// next is the next bill email, in any order of hirer and worker
func (m *billInbox) next(t *testing.T) billMail {
	t.Helper()
	select {
	case got := <-m.sent:
		return got
	case <-time.After(5 * time.Second):
		t.Fatal("no bill email was sent")
		return billMail{}
	}
}

// none checks no more bill emails arrive
func (m *billInbox) none(t *testing.T) {
	t.Helper()
	select {
	case got := <-m.sent:
		t.Fatalf("unexpected bill email to %s: %s", got.to, got.subject)
	case <-time.After(300 * time.Millisecond):
	}
}

// emailUsers gives test users an email: verified unless listed in unverified
type emailUsers struct {
	stubUsers
	unverified map[string]bool
}

func (u emailUsers) FindUserByID(ctx context.Context, id string) (*user.User, error) {
	got, err := u.stubUsers.FindUserByID(ctx, id)
	if err != nil || got == nil {
		return got, err
	}
	got.Email = id + "@example.com"
	got.IsEmailVerified = !u.unverified[id]
	return got, nil
}

// withBillMail makes bill emails go to a fake inbox; users in unverified have no verified email
func (e *env) withBillMail(unverified ...primitive.ObjectID) *billInbox {
	m := &billInbox{sent: make(chan billMail, 10)}
	e.svc.mailer = m
	skip := map[string]bool{}
	for _, id := range unverified {
		skip[id.Hex()] = true
	}
	e.svc.userRepo = emailUsers{unverified: skip}
	return m
}

func checkBill(t *testing.T, got billMail, to primitive.ObjectID, title string) {
	t.Helper()
	if got.to != to.Hex()+"@example.com" {
		t.Fatalf("bill to %s, want %s", got.to, to.Hex())
	}
	if len(got.files) != 1 || !strings.HasPrefix(got.files[0].Name, "KaamMilega-booking-") ||
		got.files[0].ContentType != "application/pdf" || !bytes.HasPrefix(got.files[0].Data, []byte("%PDF")) {
		t.Fatalf("bill attachment: %+v", got.files)
	}
	if !strings.Contains(got.subject, title) {
		t.Fatalf("subject %q, want %q", got.subject, title)
	}
}

// A paid wallet booking emails the hirer their bill and the worker their earnings receipt, each
// as a PDF, once: a second trigger sends nothing
func TestPaidWalletBookingEmailsBothBills(t *testing.T) {
	e := setup(t)
	inbox := e.withBillMail()
	worker := e.freeWorker(t, 19.07, 72.87)
	job := e.paidBookingWith(t, worker, 19.07, 72.87)

	byTo := map[string]billMail{}
	for i := 0; i < 2; i++ {
		got := inbox.next(t)
		byTo[got.to] = got
	}
	checkBill(t, byTo[job.RecruiterID.Hex()+"@example.com"], job.RecruiterID, "bill")
	checkBill(t, byTo[worker.Hex()+"@example.com"], worker, "earnings")

	e.svc.emailBills(e.job(t, job.ID))
	inbox.none(t)
}

// No verified email, no bill email for that person; the other side still gets theirs
func TestBillEmailNeedsVerifiedEmail(t *testing.T) {
	e := setup(t)
	worker := e.freeWorker(t, 19.07, 72.87)
	inbox := e.withBillMail(worker)
	job := e.paidBookingWith(t, worker, 19.07, 72.87)
	checkBill(t, inbox.next(t), job.RecruiterID, "bill")
	inbox.none(t)
}

// A cash booking is billed only once the worker says the cash came: not at the end, not on
// "not paid", but on a later "received"
func TestCashBookingBilledWhenCashReceived(t *testing.T) {
	e := setup(t)
	inbox := e.withBillMail()
	job, hirer, worker := e.acceptedBooking(t)
	hired, _ := e.svc.GetActiveJobForRecruiter(e.ctx, hirer)
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.FinishSpotJob(e.ctx, hirer, job.ID); err != nil {
		t.Fatal(err)
	}
	inbox.none(t)
	if _, err := e.svc.ConfirmCash(e.ctx, worker, job.ID, false); err != nil {
		t.Fatal(err)
	}
	inbox.none(t)
	if _, err := e.svc.ConfirmCash(e.ctx, worker, job.ID, true); err != nil {
		t.Fatal(err)
	}
	inbox.next(t)
	inbox.next(t)
	inbox.none(t)
}

// Email never holds up a payment, and a failed send is tried again: with the mailer stuck the
// booking is still paid, then a send that fails once goes through on the next try.
func TestBillEmailNeverBlocksPayment(t *testing.T) {
	e := setup(t)
	waits := billRetryWaits
	billRetryWaits = []time.Duration{10 * time.Millisecond, 10 * time.Millisecond}
	t.Cleanup(func() { billRetryWaits = waits })
	inbox := e.withBillMail()
	inbox.block = make(chan struct{})
	inbox.fails = 1
	worker := e.freeWorker(t, 19.07, 72.87)

	// The mailer stays stuck until block is closed; the watchdog frees it after 2 minutes, so a
	// payment that waited for the email shows up as a slow payment instead of a hung test
	watchdog := time.AfterFunc(2*time.Minute, func() { close(inbox.block) })
	start := time.Now()
	job := e.paidBookingWith(t, worker, 19.07, 72.87)
	if !watchdog.Stop() {
		t.Fatalf("payment waited for the stuck email (%v)", time.Since(start))
	}
	if j := e.job(t, job.ID); j.PaidAt == nil {
		t.Fatal("booking not paid")
	}
	close(inbox.block)
	inbox.next(t) // the first send failed and was tried again
	inbox.next(t)
	inbox.none(t)
}

// When every try fails, nothing is recorded as sent, so a later trigger still sends both bills
func TestFailedBillEmailIsNotMarkedSent(t *testing.T) {
	e := setup(t)
	waits := billRetryWaits
	billRetryWaits = []time.Duration{10 * time.Millisecond, 10 * time.Millisecond}
	t.Cleanup(func() { billRetryWaits = waits })
	inbox := e.withBillMail()
	inbox.fails = 6 // three tries for each side
	other := e.freeWorker(t, 19.07, 72.87)
	job2 := e.paidBookingWith(t, other, 19.07, 72.87)
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		inbox.mu.Lock()
		left := inbox.fails
		inbox.mu.Unlock()
		if left == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d sends never tried", left)
		}
	}
	inbox.none(t) // also lets the last failed try clear its mark
	e.svc.emailBills(e.job(t, job2.ID))
	inbox.next(t)
	inbox.next(t)
}
