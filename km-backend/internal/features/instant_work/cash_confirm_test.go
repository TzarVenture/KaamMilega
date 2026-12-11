package instant_work

import (
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// After a cash kaam the worker reports the cash: not paid first, then received (the hirer paid
// later); never back to not paid, never on a wallet kaam or before the end, never by someone else
func TestWorkerConfirmsCash(t *testing.T) {
	e := setup(t)
	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)
	hirer := primitive.NewObjectID()
	job, err := e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{Skill: "house_cleaning", Lat: 19.07, Lng: 72.87, Address: "Andheri East", PaymentMethod: PaymentCash})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ConfirmCash(e.ctx, worker, job.ID, true); !errors.Is(err, ErrCashConfirm) {
		t.Fatalf("confirming before the kaam ended: %v", err)
	}
	hired, _ := e.svc.GetActiveJobForRecruiter(e.ctx, hirer)
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.FinishSpotJob(e.ctx, hirer, job.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.ConfirmCash(e.ctx, primitive.NewObjectID(), job.ID, true); !errors.Is(err, ErrUnauthorizedJob) {
		t.Fatalf("someone else confirming: %v", err)
	}
	got, err := e.svc.ConfirmCash(e.ctx, worker, job.ID, false)
	if err != nil || got.CashStatus != CashNotPaid {
		t.Fatalf("not paid: %v %+v", err, got)
	}
	if got, err = e.svc.ConfirmCash(e.ctx, worker, job.ID, true); err != nil || got.CashStatus != CashReceived {
		t.Fatalf("received after not paid: %v", err)
	}
	if _, err := e.svc.ConfirmCash(e.ctx, worker, job.ID, false); !errors.Is(err, ErrCashConfirm) {
		t.Fatalf("back to not paid: %v", err)
	}
	if j := e.job(t, job.ID); j.CashStatus != CashReceived {
		t.Fatalf("stored cash_status %q", j.CashStatus)
	}
}
