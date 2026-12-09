package instant_work

import (
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// paidBookingWith runs one booking through to paid with the given worker and frees them again
func (e *env) paidBookingWith(t *testing.T, worker primitive.ObjectID, lat, lng float64) *InstantJob {
	t.Helper()
	job := e.openJob(t)
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	hired, _ := e.svc.GetActiveJobForRecruiter(e.ctx, job.RecruiterID)
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode); err != nil {
		t.Fatal(err)
	}
	hired, _ = e.svc.GetActiveJobForRecruiter(e.ctx, job.RecruiterID)
	if _, err := e.svc.CompleteSpotJob(e.ctx, worker, job.ID, hired.Codes.EndCode); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ToggleAvailability(e.ctx, worker, ToggleAvailabilityRequest{IsFreeNow: true, Skill: "house_cleaning", Lat: lat, Lng: lng}); err != nil {
		t.Fatal(err)
	}
	return job
}

// "Book again" copies the old booking and offers it first to the same worker, even when another
// free worker is nearer. If they say no, it goes on to the others as usual.
func TestBookAgainAsksSameWorkerFirst(t *testing.T) {
	e := setup(t)
	old := e.freeWorker(t, 19.09, 72.89) // about 3 km away
	past := e.paidBookingWith(t, old, 19.09, 72.89)
	hirer := past.RecruiterID
	near := e.freeWorker(t, 19.071, 72.871) // a few hundred metres away

	again, err := e.svc.BookAgain(e.ctx, hirer, past.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID == past.ID || again.Status != JobStatusDispatching || again.Skill != past.Skill ||
		again.Address != past.Address || again.DurationHours != past.DurationHours {
		t.Fatalf("copied booking: %+v", again)
	}
	if again.PreferredWorkerID == nil || *again.PreferredWorkerID != old {
		t.Fatalf("preferred worker: %v", again.PreferredWorkerID)
	}
	if got := offeredTo(e.job(t, again.ID)); got != old {
		t.Fatalf("first offer went to %s, want the old worker", got.Hex())
	}

	if err := e.svc.DeclineOffer(e.ctx, old, again.ID); err != nil {
		t.Fatal(err)
	}
	if got := offeredTo(e.job(t, again.ID)); got != near {
		t.Fatalf("after the old worker said no, offer went to %s", got.Hex())
	}

	// Someone else's booking can't be booked again
	if _, err := e.svc.BookAgain(e.ctx, primitive.NewObjectID(), past.ID); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("stranger: %v", err)
	}
	// One live booking at a time, as with any booking
	if _, err := e.svc.BookAgain(e.ctx, hirer, past.ID); !errors.Is(err, ErrOpenJobExists) {
		t.Fatalf("second live booking: %v", err)
	}
}

// When the old worker is not free, the booking goes straight to the others
func TestBookAgainWhenOldWorkerIsBusy(t *testing.T) {
	e := setup(t)
	old := e.freeWorker(t, 19.09, 72.89)
	past := e.paidBookingWith(t, old, 19.09, 72.89)
	if _, err := e.svc.ToggleAvailability(e.ctx, old, ToggleAvailabilityRequest{IsFreeNow: false}); err != nil {
		t.Fatal(err)
	}
	near := e.freeWorker(t, 19.071, 72.871)

	again, err := e.svc.BookAgain(e.ctx, past.RecruiterID, past.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := offeredTo(e.job(t, again.ID)); got != near {
		t.Fatalf("offer went to %s, want the free worker", got.Hex())
	}
}

// A booking nobody accepted can still be booked again: same details, no worker preferred
func TestBookAgainWithoutWorker(t *testing.T) {
	e := setup(t)
	past := e.openJob(t)
	if _, err := e.svc.CancelSpotJob(e.ctx, past.RecruiterID, past.ID); err != nil {
		t.Fatal(err)
	}
	again, err := e.svc.BookAgain(e.ctx, past.RecruiterID, past.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.PreferredWorkerID != nil || again.Skill != past.Skill {
		t.Fatalf("booking again without a worker: %+v", again)
	}
}
