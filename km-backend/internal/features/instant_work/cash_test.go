package instant_work

import (
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// cashJob is a cash booking from a hirer with nothing in their wallet
func (e *env) cashJob(t *testing.T) *InstantJob {
	t.Helper()
	job, err := e.svc.CreateSpotJob(e.ctx, primitive.NewObjectID(), CreateInstantJobRequest{
		Skill: "house_cleaning", Lat: 19.07, Lng: 72.87, Address: "Andheri East", PaymentMethod: "cash",
	})
	if err != nil {
		t.Fatal(err)
	}
	return job
}

// A cash booking needs no wallet money, uses 3 of the worker's credits, and the finish code
// closes it as paid in cash: nothing moves through either wallet
func TestCashBooking(t *testing.T) {
	e := setup(t)
	job := e.cashJob(t)
	if job.PaymentMethod != PaymentCash || job.CreditCost != 3 {
		t.Fatalf("cash booking: method %q credits %d", job.PaymentMethod, job.CreditCost)
	}

	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	if got := e.credits(t, worker); got != passQuota-3 {
		t.Fatalf("credits after a cash accept: %d, want %d", got, passQuota-3)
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
	if done.Status != JobStatusClosed || done.PaidAt == nil || done.Amount <= 0 || done.PaymentMethod != PaymentCash {
		t.Fatalf("after the finish code: %+v", done)
	}
	hirerMain, workerEarnings := e.balances(t, job.RecruiterID, worker)
	if hirerMain != 0 || workerEarnings != 0 {
		t.Fatalf("wallets moved on a cash booking: hirer %.2f worker %.2f", hirerMain, workerEarnings)
	}
}

// A worker with fewer than 3 credits doesn't see cash bookings and can't take one; wallet bookings
// still work with 1 credit
func TestCashNeedsThreeCredits(t *testing.T) {
	e := setup(t)
	cash := e.cashJob(t)
	worker := e.freeWorker(t, 19.071, 72.871)
	e.exec(t, `UPDATE instant_passes SET quota_remaining = 2 WHERE user_id = ?`, worker.Hex())
	e.exec(t, `UPDATE instant_workers SET quota_remaining = 2 WHERE user_id = ?`, worker.Hex())
	e.exec(t, `UPDATE instant_jobs SET offer_mode = 'open' WHERE id = ?`, cash.ID.Hex())

	if e.sees(t, worker, cash.ID) {
		t.Fatal("a worker with 2 credits sees a cash booking")
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, cash.ID); !errors.Is(err, ErrCashNeedsCredits) {
		t.Fatalf("claiming cash with 2 credits: %v", err)
	}
	if got := e.credits(t, worker); got != 2 {
		t.Fatalf("a failed claim took credits: %d left", got)
	}

	wallet := e.openJob(t)
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, wallet.ID); err != nil {
		t.Fatalf("wallet booking with 2 credits: %v", err)
	}
	if got := e.credits(t, worker); got != 1 {
		t.Fatalf("credits after a wallet accept: %d", got)
	}
}

// The worker of a cancelled cash booking gets all 3 credits back
func TestCashCancelReturnsCredits(t *testing.T) {
	e := setup(t)
	job := e.cashJob(t)
	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CancelSpotJob(e.ctx, job.RecruiterID, job.ID); err != nil {
		t.Fatal(err)
	}
	if got := e.credits(t, worker); got != passQuota {
		t.Fatalf("credits after the hirer cancelled: %d, want %d", got, passQuota)
	}

	// Book again keeps paying in cash
	again, err := e.svc.BookAgain(e.ctx, job.RecruiterID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.PaymentMethod != PaymentCash {
		t.Fatalf("booked again as %q", again.PaymentMethod)
	}
}

func TestPaymentMethodChecked(t *testing.T) {
	e := setup(t)
	hirer := primitive.NewObjectID()
	_, err := e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{
		Skill: "house_cleaning", Lat: 19.07, Lng: 72.87, Address: "Andheri East", PaymentMethod: "cheque",
	})
	if err == nil {
		t.Fatal("an unknown payment method was accepted")
	}
	// Wallet stays the default, and still needs money for one hour
	if _, err := e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{
		Skill: "house_cleaning", Lat: 19.07, Lng: 72.87, Address: "Andheri East",
	}); err == nil {
		t.Fatal("a wallet booking with an empty wallet was accepted")
	}
}
