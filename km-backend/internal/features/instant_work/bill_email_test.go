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
	fail  bool
}

func (m *billInbox) SendWithAttachments(to, subject, body string, files []notification.Attachment) error {
	if m.block != nil {
		<-m.block
	}
	m.mu.Lock()
	fail := m.fail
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

// Email never holds up or undoes a payment: with the mailer stuck the booking is still paid
// straight away, and a failed send is tried again on the next trigger
func TestBillEmailNeverBlocksPayment(t *testing.T) {
	e := setup(t)
	inbox := e.withBillMail()
	inbox.block = make(chan struct{})
	inbox.fail = true
	worker := e.freeWorker(t, 19.07, 72.87)

	// The mailer stays stuck until block is closed, so if paying waited for the email it would
	// never finish
	paid := make(chan *InstantJob, 1)
	go func() { paid <- e.paidBookingWith(t, worker, 19.07, 72.87) }()
	var job *InstantJob
	select {
	case job = <-paid:
	case <-time.After(2 * time.Minute):
		close(inbox.block)
		t.Fatal("payment waited for the stuck email")
	}
	if j := e.job(t, job.ID); j.PaidAt == nil {
		t.Fatal("booking not paid")
	}

	close(inbox.block) // the stuck sends now fail
	time.Sleep(300 * time.Millisecond)
	inbox.none(t)
	inbox.mu.Lock()
	inbox.fail = false
	inbox.mu.Unlock()
	e.svc.emailBills(e.job(t, job.ID))
	inbox.next(t)
	inbox.next(t)
}
