package instant_work

import (
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func (e *env) workerCount(t *testing.T, worker primitive.ObjectID, column string) int {
	t.Helper()
	var n []int
	if err := e.pg.DB.Raw(`SELECT `+column+` FROM instant_workers WHERE user_id = ?`, worker.Hex()).Scan(&n).Error; err != nil || len(n) == 0 {
		t.Fatalf("%s: %v", column, err)
	}
	return n[0]
}

// acceptedByNearest is a booking the nearest of two free workers accepted
func (e *env) acceptedByNearest(t *testing.T) (job *InstantJob, first, second primitive.ObjectID) {
	t.Helper()
	first = e.freeWorker(t, 19.071, 72.871)
	second = e.freeWorker(t, 19.075, 72.875)
	job = e.openJob(t)
	if offeredTo(job) != first {
		t.Fatalf("first offer went to %v", job.OfferedTo)
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, first, job.ID); err != nil {
		t.Fatal(err)
	}
	return job, first, second
}

// The worker cancels before the start code: the booking goes back into the search to the next
// worker, the cancel is counted, the credit stays used, and they can't take it again
func TestWorkerWithdrawReturnsBookingToSearch(t *testing.T) {
	e := setup(t)
	job, first, second := e.acceptedByNearest(t)
	creditsAfterAccept := e.credits(t, first)

	if _, err := e.svc.WithdrawJob(e.ctx, second, job.ID); !errors.Is(err, ErrUnauthorizedJob) {
		t.Fatalf("another worker cancelling: %v", err)
	}
	back, err := e.svc.WithdrawJob(e.ctx, first, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if back.Status != JobStatusDispatching || back.CandidateID != nil || back.MatchedAt != nil {
		t.Fatalf("after the worker cancel: %+v", back)
	}
	got := e.job(t, job.ID)
	if offeredTo(got) != second {
		t.Fatalf("next offer went to %v, want the other worker", got.OfferedTo)
	}
	if n := e.workerCount(t, first, "cancels"); n != 1 {
		t.Fatalf("cancels = %d", n)
	}
	if c := e.credits(t, first); c != creditsAfterAccept {
		t.Fatalf("credits %d, want %d (not given back)", c, creditsAfterAccept)
	}
	if active, _ := e.svc.GetActiveJobForCandidate(e.ctx, first); active != nil {
		t.Fatal("the booking is still the worker's active kaam")
	}

	// Open to everyone: the worker who cancelled still can't take it back
	e.exec(t, `UPDATE instant_jobs SET offer_mode = 'open', offered_to = NULL WHERE id = ?`, job.ID.Hex())
	if _, err := e.svc.ClaimSpotGig(e.ctx, first, job.ID); !errors.Is(err, ErrGigUnavailable) {
		t.Fatalf("claiming a booking they cancelled: %v", err)
	}
	if _, err := e.svc.WithdrawJob(e.ctx, first, job.ID); err == nil {
		t.Fatal("cancelling twice worked")
	}
}

// A worker late past the no-show time: the hirer's cancel is free and the worker gets no credit back
func TestHirerCancelIsFreeWhenWorkerDoesNotCome(t *testing.T) {
	e := setup(t)
	job, first, _ := e.acceptedByNearest(t)
	creditsAfterAccept := e.credits(t, first)
	before, _ := e.balances(t, job.RecruiterID, primitive.NewObjectID())

	e.exec(t, `UPDATE instant_jobs SET matched_at = now() - interval '50 minutes' WHERE id = ?`, job.ID.Hex())
	active, err := e.svc.GetActiveJobForRecruiter(e.ctx, job.RecruiterID)
	if err != nil || active.NoShowAt == nil {
		t.Fatalf("no_show_at missing: %v", err)
	}
	cancelled, err := e.svc.CancelSpotJob(e.ctx, job.RecruiterID, job.ID)
	if err != nil || cancelled.Status != JobStatusCancelled {
		t.Fatalf("cancel: %v", err)
	}
	if after, _ := e.balances(t, job.RecruiterID, primitive.NewObjectID()); after != before {
		t.Fatalf("hirer paid %.2f for a worker who never came", before-after)
	}
	if c := e.credits(t, first); c != creditsAfterAccept {
		t.Fatalf("credits %d, want %d", c, creditsAfterAccept)
	}
	if n := e.workerCount(t, first, "no_shows"); n != 1 {
		t.Fatalf("no_shows = %d", n)
	}
}

// Nobody arrived by the auto-cancel time: the background job cancels it; an arrived worker is kept
func TestNoShowAutoCancels(t *testing.T) {
	e := setup(t)
	job, first, second := e.acceptedByNearest(t)
	kept := e.openJob(t)
	if _, err := e.svc.ClaimSpotGig(e.ctx, second, kept.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.MarkArrived(e.ctx, second, kept.ID, nil); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `UPDATE instant_jobs SET matched_at = now() - interval '91 minutes' WHERE id IN (?, ?)`, job.ID.Hex(), kept.ID.Hex())
	if _, err := e.svc.AdvanceOffers(e.ctx); err != nil {
		t.Fatal(err)
	}
	if s := e.job(t, job.ID).Status; s != JobStatusCancelled {
		t.Fatalf("no-show booking is %s", s)
	}
	if s := e.job(t, kept.ID).Status; s != JobStatusAccepted {
		t.Fatalf("booking with an arrived worker is %s", s)
	}
	if n := e.workerCount(t, first, "no_shows"); n != 1 {
		t.Fatalf("no_shows = %d", n)
	}
}
