package instant_work

import (
	"errors"
	"sync"
	"testing"
	"time"

	"km-backend/internal/features/wallet"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// acceptedJob is a booking a worker with a full pass has just accepted
func (e *env) acceptedJob(t *testing.T) (job *InstantJob, worker primitive.ObjectID) {
	t.Helper()
	worker = primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)
	job = e.openJob(t)
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	return job, worker
}

// pastFreeWindow moves the accept back so a cancel now is charged
func (e *env) pastFreeWindow(t *testing.T, job *InstantJob) {
	t.Helper()
	e.exec(t, `UPDATE instant_jobs SET matched_at = now() - interval '3 minutes' WHERE id = ?`, job.ID.Hex())
}

// balances is the hirer's main balance and the worker's earnings, in rupees
func (e *env) balances(t *testing.T, hirer, worker primitive.ObjectID) (hirerMain, workerEarnings float64) {
	t.Helper()
	hw, err := e.wallet.GetWalletSummary(e.ctx, hirer.Hex())
	if err != nil {
		t.Fatal(err)
	}
	ww, err := e.wallet.GetWalletSummary(e.ctx, worker.Hex())
	if err != nil {
		t.Fatal(err)
	}
	return hw.MainBalance, ww.EarningsBalance
}

// Cancelling more than 2 minutes after a worker accepted pays the worker ₹20 from the hirer's
// wallet, and the worker gets their pass credit back
func TestCancelAfterAcceptChargesFee(t *testing.T) {
	e := setup(t)
	job, worker := e.acceptedJob(t)
	hirer := job.RecruiterID
	e.pastFreeWindow(t, job)

	cancelled, err := e.svc.CancelSpotJob(e.ctx, hirer, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != JobStatusCancelled || cancelled.Amount != 20 || cancelled.PaidAt == nil || cancelled.CancelledAt == nil {
		t.Fatalf("cancelled booking: %s ₹%.2f paid=%v", cancelled.Status, cancelled.Amount, cancelled.PaidAt)
	}
	if h, w := e.balances(t, hirer, worker); h != 480 || w != 20 {
		t.Fatalf("hirer ₹%.2f worker ₹%.2f", h, w)
	}
	if got := e.credits(t, worker); got != passQuota {
		t.Fatalf("worker credits %d, want %d back", got, passQuota)
	}
	if active, _ := e.svc.GetActiveJobForCandidate(e.ctx, worker); active != nil {
		t.Fatalf("worker still held: %+v", active)
	}
	var kaam int
	e.pg.DB.Raw(`SELECT coalesce(max(total_gigs), 0) FROM instant_workers WHERE user_id = ?`, worker.Hex()).Scan(&kaam)
	if kaam != 0 {
		t.Fatalf("cancelled booking counted as kaam done: %d", kaam)
	}
	// The returned credit doesn't make the pass refundable as unused
	pass, _ := e.repo.GetActivePassByUserID(e.ctx, worker)
	if _, err := e.repo.RefundUnusedPass(e.ctx, pass.ID, true); !errors.Is(err, ErrPassUsed) {
		t.Fatalf("refunding a pass that unlocked a booking: %v", err)
	}
}

// Inside the first 2 minutes the hirer cancels for free; the worker still gets their credit back
func TestCancelInsideFreeWindow(t *testing.T) {
	e := setup(t)
	job, worker := e.acceptedJob(t)
	hirer := job.RecruiterID

	cancelled, err := e.svc.CancelSpotJob(e.ctx, hirer, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != JobStatusCancelled || cancelled.Amount != 0 || cancelled.PaidAt != nil {
		t.Fatalf("free cancel: %s ₹%.2f paid=%v", cancelled.Status, cancelled.Amount, cancelled.PaidAt)
	}
	if h, w := e.balances(t, hirer, worker); h != 500 || w != 0 {
		t.Fatalf("hirer ₹%.2f worker ₹%.2f", h, w)
	}
	if got := e.credits(t, worker); got != passQuota {
		t.Fatalf("worker credits %d, want %d back", got, passQuota)
	}
}

// A hirer whose wallet can't cover the fee still cancels, without it: the worker isn't left
// travelling to a booking nobody wants
func TestCancelWithShortWalletSkipsFee(t *testing.T) {
	e := setup(t)
	job, worker := e.acceptedJob(t)
	hirer := job.RecruiterID
	e.pastFreeWindow(t, job)
	if _, _, err := e.wallet.RecordTransaction(e.ctx, wallet.RecordTransactionInput{
		UserID: hirer, Type: wallet.TypeDebit, TargetBalance: wallet.BalanceMain, Category: wallet.CategoryWithdrawal,
		Amount: 485, ReferenceID: "spend:" + primitive.NewObjectID().Hex(), Description: "test",
	}); err != nil {
		t.Fatal(err)
	}

	cancelled, err := e.svc.CancelSpotJob(e.ctx, hirer, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != JobStatusCancelled || cancelled.Amount != 0 {
		t.Fatalf("short wallet cancel: %s ₹%.2f", cancelled.Status, cancelled.Amount)
	}
	if h, w := e.balances(t, hirer, worker); h != 15 || w != 0 {
		t.Fatalf("hirer ₹%.2f worker ₹%.2f", h, w)
	}
}

// Once the worker has started, cancelling is refused (the hirer finishes instead). Nobody but
// the hirer can cancel.
func TestCancelRefusedAfterStartAndForOthers(t *testing.T) {
	e := setup(t)
	job, worker := e.acceptedJob(t)
	hirer := job.RecruiterID

	if _, err := e.svc.CancelSpotJob(e.ctx, worker, job.ID); !errors.Is(err, ErrUnauthorizedJob) {
		t.Fatalf("worker cancelling the hirer's booking: %v", err)
	}
	if _, err := e.svc.CancelSpotJob(e.ctx, primitive.NewObjectID(), job.ID); !errors.Is(err, ErrUnauthorizedJob) {
		t.Fatalf("stranger cancelling: %v", err)
	}
	hired, _ := e.svc.GetActiveJobForRecruiter(e.ctx, hirer)
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CancelSpotJob(e.ctx, hirer, job.ID); !errors.Is(err, ErrJobWrongState) {
		t.Fatalf("cancelling started work: %v", err)
	}
	if got := e.credits(t, worker); got != passQuota-1 {
		t.Fatalf("worker credits %d after a refused cancel", got)
	}
}

// A cancel and the start code at the same moment: exactly one wins, and money moves only if the
// cancel won
func TestCancelRacingStart(t *testing.T) {
	e := setup(t)
	for i := 0; i < 5; i++ {
		job, worker := e.acceptedJob(t)
		hirer := job.RecruiterID
		e.pastFreeWindow(t, job)
		hired, _ := e.svc.GetActiveJobForRecruiter(e.ctx, hirer)

		var wg sync.WaitGroup
		var cancelErr, startErr error
		wg.Add(2)
		go func() { defer wg.Done(); _, cancelErr = e.svc.CancelSpotJob(e.ctx, hirer, job.ID) }()
		go func() {
			defer wg.Done()
			_, startErr = e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode)
		}()
		wg.Wait()

		if (cancelErr == nil) == (startErr == nil) {
			t.Fatalf("round %d: cancel=%v start=%v, want exactly one to win", i, cancelErr, startErr)
		}
		h, w := e.balances(t, hirer, worker)
		if cancelErr == nil && (h != 480 || w != 20) || startErr == nil && (h != 500 || w != 0) {
			t.Fatalf("round %d: cancel=%v hirer ₹%.2f worker ₹%.2f", i, cancelErr, h, w)
		}
	}
}

// The worker's history lists a booking cancelled after they accepted, with what they got for it.
// A booking cancelled before anyone accepted never shows there.
func TestWorkerHistoryShowsCancelledBooking(t *testing.T) {
	e := setup(t)
	job, worker := e.acceptedJob(t)
	e.pastFreeWindow(t, job)
	if _, err := e.svc.CancelSpotJob(e.ctx, job.RecruiterID, job.ID); err != nil {
		t.Fatal(err)
	}
	unaccepted := e.openJob(t)
	if _, err := e.svc.CancelSpotJob(e.ctx, unaccepted.RecruiterID, unaccepted.ID); err != nil {
		t.Fatal(err)
	}

	mine, err := e.svc.CandidateHistory(e.ctx, worker, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(mine.Items) != 1 || mine.Items[0].ID != job.ID || mine.Items[0].Status != JobStatusCancelled || mine.Items[0].Amount != 20 {
		t.Fatalf("worker history: %+v", mine)
	}
}

// While the worker is on the way, the hirer's booking says what cancelling costs and until when
// it is free, so the confirm sheet never hard-codes it. The worker's view and a started booking
// carry neither.
func TestHirerSeesCancelTerms(t *testing.T) {
	e := setup(t)
	job, worker := e.acceptedJob(t)
	hirer := job.RecruiterID

	for name, view := range map[string]func() (*InstantJob, error){
		"active": func() (*InstantJob, error) { return e.svc.GetActiveJobForRecruiter(e.ctx, hirer) },
		"by id":  func() (*InstantJob, error) { return e.svc.GetJob(e.ctx, hirer, job.ID) },
	} {
		got, err := view()
		if err != nil {
			t.Fatal(err)
		}
		if got.CancelFee != 20 || got.FreeCancelUntil == nil || got.MatchedAt == nil ||
			!got.FreeCancelUntil.Equal(got.MatchedAt.Add(2*time.Minute)) {
			t.Fatalf("%s: cancel_fee ₹%.2f free_cancel_until %v matched %v", name, got.CancelFee, got.FreeCancelUntil, got.MatchedAt)
		}
	}
	mine, _ := e.svc.GetActiveJobForCandidate(e.ctx, worker)
	if mine.CancelFee != 0 || mine.FreeCancelUntil != nil {
		t.Fatalf("worker sees cancel terms: %+v", mine)
	}

	hired, _ := e.svc.GetActiveJobForRecruiter(e.ctx, hirer)
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode); err != nil {
		t.Fatal(err)
	}
	started, _ := e.svc.GetActiveJobForRecruiter(e.ctx, hirer)
	if started.CancelFee != 0 || started.FreeCancelUntil != nil {
		t.Fatalf("started booking shows cancel terms: %+v", started)
	}
}

// The credit goes back only to the pass that paid for the accept. A worker who used their last
// credit and bought a new pass before the cancel keeps the new pass untouched and refundable.
func TestCancelLeavesANewerPassAlone(t *testing.T) {
	e := setup(t)
	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, 1)
	job := e.openJob(t)
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	fresh := e.passWithCredits(t, worker, passQuota)

	if _, err := e.svc.CancelSpotJob(e.ctx, job.RecruiterID, job.ID); err != nil {
		t.Fatal(err)
	}
	if got := e.credits(t, worker); got != passQuota {
		t.Fatalf("new pass credits %d", got)
	}
	if _, err := e.repo.RefundUnusedPass(e.ctx, fresh.ID, true); err != nil {
		t.Fatalf("new pass no longer refundable: %v", err)
	}
}

// A hirer with no open booking (a new hirer, or one whose booking is over) gets no booking and
// no error from the active-job read; the cancel terms must not trip over the missing booking
func TestHirerWithNoOpenBooking(t *testing.T) {
	e := setup(t)
	for name, hirer := range map[string]primitive.ObjectID{
		"never booked": primitive.NewObjectID(),
		"booking over": e.closedBookingHirer(t),
	} {
		got, err := e.svc.GetActiveJobForRecruiter(e.ctx, hirer)
		if err != nil || got != nil {
			t.Fatalf("%s: got %+v, err %v", name, got, err)
		}
	}
}

// closedBookingHirer is a hirer whose only booking was cancelled before anyone accepted
func (e *env) closedBookingHirer(t *testing.T) primitive.ObjectID {
	t.Helper()
	job := e.openJob(t)
	if _, err := e.svc.CancelSpotJob(e.ctx, job.RecruiterID, job.ID); err != nil {
		t.Fatal(err)
	}
	return job.RecruiterID
}
