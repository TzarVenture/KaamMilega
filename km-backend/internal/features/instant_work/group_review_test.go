package instant_work

import (
	"context"
	"testing"

	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// A worker backing out after the search ended puts their place back into search; when that search
// runs out too, the hirer hears about it
func TestGroupPlaceSearchedAgainStillEndsWithPush(t *testing.T) {
	e := setup(t)
	pushes := &sentPushes{ch: make(chan notification.CreateNotificationRequest, 50)}
	e.svc.notifService = pushes
	w1 := e.freeWorker(t, 19.071, 72.871)
	w2 := e.freeWorker(t, 19.072, 72.872)
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 1000)
	first, err := e.bookGroup(hirer, 3)
	if err != nil {
		t.Fatal(err)
	}
	g := e.group(t, hirer, *first.GroupID)
	for i, w := range []primitive.ObjectID{w1, w2} {
		if _, err := e.svc.ClaimSpotGig(e.ctx, w, g.Jobs[i].ID); err != nil {
			t.Fatal(err)
		}
	}
	e.exec(t, `UPDATE instant_jobs SET expires_at = now() - interval '1 second' WHERE id = ?`, g.Jobs[2].ID.Hex())
	if _, err := e.svc.AdvanceOffers(e.ctx); err != nil {
		t.Fatal(err)
	}
	pushes.next(t, "instant_group_search_ended") // 2 of 3

	if _, err := e.svc.WithdrawJob(e.ctx, w1, g.Jobs[0].ID); err != nil {
		t.Fatalf("w1 backing out: %v", err)
	}
	e.exec(t, `UPDATE instant_jobs SET expires_at = now() - interval '1 second' WHERE id = ?`, g.Jobs[0].ID.Hex())
	if _, err := e.svc.AdvanceOffers(e.ctx); err != nil {
		t.Fatal(err)
	}
	if push := pushes.next(t, "instant_group_search_ended"); push.Title != "1 of 3 workers found" {
		t.Fatalf("second end push: %q", push.Title)
	}
}

// claimOnCancel lets a worker take a place just as the hirer's whole-booking cancel reaches it
type claimOnCancel struct {
	InstantWorkRepository
	claim func(jobID primitive.ObjectID)
	done  bool
}

func (r *claimOnCancel) CancelJob(ctx context.Context, jobID, recruiterID primitive.ObjectID) (*InstantJob, error) {
	if !r.done {
		r.done = true
		r.claim(jobID)
	}
	return r.InstantWorkRepository.CancelJob(ctx, jobID, recruiterID)
}

// A worker accepting a place while the hirer cancels the whole booking doesn't leave that worker
// coming to a booking the hirer sees as cancelled
func TestCancelGroupRacingAClaim(t *testing.T) {
	e := setup(t)
	w := e.freeWorker(t, 19.071, 72.871)
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 1000)
	first, err := e.bookGroup(hirer, 2)
	if err != nil {
		t.Fatal(err)
	}
	race := &claimOnCancel{InstantWorkRepository: e.svc.repo}
	race.claim = func(jobID primitive.ObjectID) {
		if _, err := e.svc.ClaimSpotGig(e.ctx, w, jobID); err != nil {
			t.Fatalf("claim during cancel: %v", err)
		}
	}
	e.svc.repo = race

	got, err := e.svc.CancelGroup(e.ctx, hirer, *first.GroupID)
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range got.Jobs {
		if j.Status != JobStatusCancelled {
			t.Fatalf("place %s left %s after cancelling the booking", j.ID.Hex(), j.Status)
		}
	}
	if got.Status != GroupCancelled {
		t.Fatalf("group %s", got.Status)
	}
}

// A worker with a live offer on one place who takes another place from the open list frees the
// first place's offer at once
func TestTakingOnePlaceFreesYourOfferOnAnother(t *testing.T) {
	e := setup(t)
	w := e.freeWorker(t, 19.071, 72.871)
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 1000)
	first, err := e.bookGroup(hirer, 2)
	if err != nil {
		t.Fatal(err)
	}
	g := e.group(t, hirer, *first.GroupID)
	a, b := g.Jobs[0], g.Jobs[1]
	if offeredTo(&a) != w || b.OfferMode != offerModeOpen {
		t.Fatalf("setup: A offered to %v, B mode %s", a.OfferedTo, b.OfferMode)
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, w, b.ID); err != nil {
		t.Fatal(err)
	}
	if got := e.job(t, a.ID); got.OfferedTo != nil && *got.OfferedTo == w {
		t.Fatal("A is still waiting on the worker who took B")
	}
	if out := e.offerOutcome(t, a.ID, w); out == "pending" {
		t.Fatal("w's offer on A still pending")
	}
}

// Book again asks first only the workers who did the job, not ones whose place was cancelled
func TestBookAgainSkipsCancelledWorkers(t *testing.T) {
	e := setup(t)
	w1 := e.freeWorker(t, 19.071, 72.871)
	w2 := e.freeWorker(t, 19.072, 72.872)
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 1000)
	first, err := e.bookGroup(hirer, 2)
	if err != nil {
		t.Fatal(err)
	}
	g := e.group(t, hirer, *first.GroupID)
	for i, w := range []primitive.ObjectID{w1, w2} {
		if _, err := e.svc.ClaimSpotGig(e.ctx, w, g.Jobs[i].ID); err != nil {
			t.Fatal(err)
		}
	}
	e.exec(t, `UPDATE instant_jobs SET status = 'CLOSED', closed_at = now() WHERE id = ?`, g.Jobs[0].ID.Hex())
	e.exec(t, `UPDATE instant_jobs SET status = 'CANCELLED', cancelled_at = now() WHERE id = ?`, g.Jobs[1].ID.Hex())
	e.exec(t, `UPDATE instant_workers SET is_free_now = true`)

	again, err := e.svc.BookAgain(e.ctx, hirer, g.Jobs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range again.Group.Jobs {
		if j.PreferredWorkerID != nil && *j.PreferredWorkerID == w2 {
			t.Fatal("book again asks the cancelled worker first")
		}
	}
	if p := again.Group.Jobs[0].PreferredWorkerID; p == nil || *p != w1 {
		t.Fatalf("first place should ask w1 first, got %v", p)
	}
}

// The open list's 20 cards are 20 bookings, however many workers each wants
func TestOpenListCountsBookingsNotPlaces(t *testing.T) {
	e := setup(t)
	single := e.openJob(t) // oldest, so 21st by places
	for i := 0; i < 4; i++ {
		hirer := primitive.NewObjectID()
		e.fund(t, hirer, 1000)
		if _, err := e.bookGroup(hirer, 5); err != nil {
			t.Fatal(err)
		}
	}
	worker := e.freeWorker(t, 19.071, 72.871)
	if !e.sees(t, worker, single.ID) {
		t.Fatal("a one-worker booking fell off the open list behind group places")
	}
}

// A place the hirer called off while it was still searching isn't counted in the end push
func TestEndPushLeavesOutPlacesTheHirerCancelled(t *testing.T) {
	e := setup(t)
	pushes := &sentPushes{ch: make(chan notification.CreateNotificationRequest, 50)}
	e.svc.notifService = pushes
	w := e.freeWorker(t, 19.071, 72.871)
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 1000)
	first, err := e.bookGroup(hirer, 3)
	if err != nil {
		t.Fatal(err)
	}
	g := e.group(t, hirer, *first.GroupID)
	if _, err := e.svc.ClaimSpotGig(e.ctx, w, g.Jobs[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CancelSpotJob(e.ctx, hirer, g.Jobs[1].ID); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `UPDATE instant_jobs SET expires_at = now() - interval '1 second' WHERE id = ?`, g.Jobs[2].ID.Hex())
	if _, err := e.svc.AdvanceOffers(e.ctx); err != nil {
		t.Fatal(err)
	}
	if push := pushes.next(t, "instant_group_search_ended"); push.Title != "1 of 2 workers found" {
		t.Fatalf("end push title %q", push.Title)
	}
}
