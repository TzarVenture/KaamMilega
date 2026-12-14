package instant_work

import (
	"errors"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func eventTypes(events []TimelineEvent) string {
	types := make([]string, len(events))
	for i, ev := range events {
		types[i] = ev.Type
	}
	return strings.Join(types, ",")
}

// The booking's timeline lists what happened in time order: photos close together are one entry
// with thumbnails
func TestBookingTimelineInOrder(t *testing.T) {
	e := setup(t)
	job, worker, _ := e.arrivedJob(t)
	for i := 0; i < 2; i++ {
		if _, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(jpegBytes, 19.07, 72.87)); err != nil {
			t.Fatal(err)
		}
	}
	hired, _ := e.svc.GetActiveJobForRecruiter(e.ctx, job.RecruiterID)
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode); err != nil {
		t.Fatal(err)
	}
	late, err := e.svc.AddJobPhoto(e.ctx, worker, job.ID, photo(jpegBytes, 19.07, 72.87))
	if err != nil {
		t.Fatal(err)
	}
	hired, _ = e.svc.GetActiveJobForRecruiter(e.ctx, job.RecruiterID)
	if _, err := e.svc.CompleteSpotJob(e.ctx, worker, job.ID, hired.Codes.EndCode); err != nil {
		t.Fatal(err)
	}
	// Spread the times out so the order doesn't depend on milliseconds; the paid time is set equal
	// to the finish, as when the wallet pays at once
	e.exec(t, `UPDATE instant_jobs SET created_at = now() - interval '60 minutes', matched_at = now() - interval '50 minutes',
		arrived_at = now() - interval '40 minutes', started_at = now() - interval '30 minutes',
		ended_at = now() - interval '10 minutes', paid_at = now() - interval '10 minutes' WHERE id = ?`, job.ID.Hex())
	e.exec(t, `UPDATE instant_job_photos SET created_at = now() - interval '35 minutes' WHERE job_id = ? AND id <> ?`, job.ID.Hex(), late.ID.Hex())
	e.exec(t, `UPDATE instant_job_photos SET created_at = now() - interval '20 minutes' WHERE id = ?`, late.ID.Hex())

	events, err := e.svc.JobTimeline(e.ctx, job.RecruiterID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventTypes(events); got != "booked,accepted,arrived,photos_added,started,photos_added,finished,paid" {
		t.Fatalf("order: %s", got)
	}
	arrived := events[2]
	if arrived.LocationVerified == nil || !*arrived.LocationVerified || arrived.DistanceM == nil || arrived.WorkerName != "Ramesh Kumar" {
		t.Fatalf("arrived: %+v", arrived)
	}
	if p := events[3]; p.PhotoCount != 2 || len(p.Thumbnails) != 2 || !strings.HasPrefix(p.Thumbnails[0], "https://signed.test/") {
		t.Fatalf("photos: %+v", p)
	}
	if p := events[5]; p.PhotoCount != 1 {
		t.Fatalf("later photo: %+v", p)
	}
	if events[7].Amount <= 0 {
		t.Fatalf("paid: %+v", events[7])
	}

	// The worker sees it too; nobody else does
	if mine, err := e.svc.JobTimeline(e.ctx, worker, job.ID); err != nil || len(mine) != len(events) {
		t.Fatalf("worker: %v %d", err, len(mine))
	}
	if _, err := e.svc.JobTimeline(e.ctx, primitive.NewObjectID(), job.ID); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("stranger: %v", err)
	}
}

// A cancelled booking ends with the cancel; one with no worker has only booked and cancelled
func TestCancelledBookingTimeline(t *testing.T) {
	e := setup(t)
	open := e.openJob(t)
	if _, err := e.svc.CancelSpotJob(e.ctx, open.RecruiterID, open.ID); err != nil {
		t.Fatal(err)
	}
	events, err := e.svc.JobTimeline(e.ctx, open.RecruiterID, open.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventTypes(events); got != "booked,cancelled" {
		t.Fatalf("order: %s", got)
	}
}

// A booking for several workers has one timeline with every worker's steps, one "booked" at the top
func TestGroupTimelineMergesWorkers(t *testing.T) {
	e := setup(t)
	e.svc.store = newMemStore()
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
		if _, err := e.svc.MarkArrived(e.ctx, w, g.Jobs[i].ID, at(19.0701, 72.87)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.svc.AddJobPhoto(e.ctx, w2, g.Jobs[1].ID, photo(jpegBytes, 19.07, 72.87)); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `UPDATE instant_jobs SET created_at = now() - interval '15 minutes', matched_at = now() - interval '10 minutes' WHERE group_id = ?`, g.ID.Hex())
	e.exec(t, `UPDATE instant_jobs SET arrived_at = now() - interval '5 minutes' WHERE id = ?`, g.Jobs[0].ID.Hex())

	events, err := e.svc.GroupTimeline(e.ctx, hirer, g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventTypes(events); got != "booked,accepted,accepted,arrived,arrived,photos_added" {
		t.Fatalf("order: %s", got)
	}
	if *events[3].JobID != g.Jobs[0].ID || *events[5].JobID != g.Jobs[1].ID || events[0].JobID != nil {
		t.Fatalf("jobs: %+v", events)
	}
	if _, err := e.svc.GroupTimeline(e.ctx, w1, g.ID); !errors.Is(err, ErrGroupNotFound) {
		t.Fatalf("worker on the group timeline: %v", err)
	}
}
