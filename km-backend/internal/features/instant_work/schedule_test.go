package instant_work

import (
	"context"
	"errors"
	"testing"
	"time"

	"km-backend/internal/common/apperr"
	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// tomorrowAt is a start time tomorrow in India
func tomorrowAt(hour, min int) time.Time {
	d := time.Now().In(indiaTime).AddDate(0, 0, 1)
	return time.Date(d.Year(), d.Month(), d.Day(), hour, min, 0, 0, indiaTime)
}

func (e *env) schedule(hirer primitive.ObjectID, at time.Time) (*InstantJob, error) {
	return e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{
		Skill: "house_cleaning", Lat: 19.07, Lng: 72.87, Address: "Andheri East", ScheduledAt: &at,
	})
}

// A scheduled booking waits without asking anyone, lets the hirer book now meanwhile, and starts
// the usual search 30 minutes before its time
func TestScheduledBookingSearchesBeforeItsTime(t *testing.T) {
	e := setup(t)
	worker := e.freeWorker(t, 19.071, 72.871)
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 500)

	at := tomorrowAt(10, 0)
	job, err := e.schedule(hirer, at)
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != JobStatusScheduled || job.ScheduledAt == nil || !job.ScheduledAt.Equal(at) || job.OffersMade != 0 {
		t.Fatalf("new scheduled booking: %+v", job)
	}
	if _, err := e.svc.AdvanceOffers(e.ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.job(t, job.ID); got.Status != JobStatusScheduled || got.OfferedTo != nil {
		t.Fatalf("a booking for tomorrow went out: %s", got.Status)
	}
	if e.sees(t, worker, job.ID) {
		t.Fatal("a worker sees a booking for tomorrow")
	}

	// Booking now still works, and the scheduled one isn't the active booking
	now, err := e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{Skill: "house_cleaning", Lat: 19.07, Lng: 72.87, Address: "Andheri East"})
	if err != nil {
		t.Fatalf("booking now beside a scheduled booking: %v", err)
	}
	if active, _ := e.svc.GetActiveJobForRecruiter(e.ctx, hirer); active == nil || active.ID != now.ID {
		t.Fatal("the active booking is not the one booked now")
	}
	if _, err := e.svc.CancelSpotJob(e.ctx, hirer, now.ID); err != nil {
		t.Fatal(err)
	}

	// 20 minutes before its time, the search starts and runs until the chosen time
	e.exec(t, `UPDATE instant_jobs SET scheduled_at = now() + interval '20 minutes', expires_at = now() + interval '20 minutes' WHERE id = ?`, job.ID.Hex())
	if _, err := e.svc.AdvanceOffers(e.ctx); err != nil {
		t.Fatal(err)
	}
	got := e.job(t, job.ID)
	if got.Status != JobStatusDispatching || got.OfferedTo == nil || *got.OfferedTo != worker {
		t.Fatalf("at search time: status %s offered to %v", got.Status, got.OfferedTo)
	}
	if !got.ExpiresAt.Equal(*got.ScheduledAt) {
		t.Fatalf("search ends at %v, want the chosen time %v", got.ExpiresAt, got.ScheduledAt)
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatalf("accepting a scheduled booking: %v", err)
	}
}

// Nobody accepted by the chosen time: the booking ends as expired
func TestScheduledBookingNobodyAccepts(t *testing.T) {
	e := setup(t)
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 500)
	job, err := e.schedule(hirer, tomorrowAt(11, 30))
	if err != nil {
		t.Fatal(err)
	}
	e.exec(t, `UPDATE instant_jobs SET scheduled_at = now() + interval '5 minutes', expires_at = now() + interval '5 minutes' WHERE id = ?`, job.ID.Hex())
	if _, err := e.svc.AdvanceOffers(e.ctx); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `UPDATE instant_jobs SET scheduled_at = now() - interval '1 second', expires_at = now() - interval '1 second' WHERE id = ?`, job.ID.Hex())
	if _, err := e.svc.AdvanceOffers(e.ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.job(t, job.ID); got.Status != JobStatusExpired {
		t.Fatalf("after the chosen time with nobody: %s", got.Status)
	}
}

// sentPushes records the pushes the service sends (it sends them in the background)
type sentPushes struct {
	notification.NotificationService
	ch chan notification.CreateNotificationRequest
}

func (p *sentPushes) CreateNotification(_ context.Context, req notification.CreateNotificationRequest) (*notification.Notification, error) {
	p.ch <- req
	return &notification.Notification{}, nil
}

// next is the next push of this type, waiting up to 2 seconds for it
func (p *sentPushes) next(t *testing.T, kind string) notification.CreateNotificationRequest {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case req := <-p.ch:
			if req.Type == kind {
				return req
			}
		case <-deadline:
			t.Fatalf("no %s push sent", kind)
		}
	}
}

// A booked-now search that runs out with nobody ends in the background, closes the offer still out
// and tells the hirer, without them opening the app. One still searching is left alone.
func TestBookingNobodyAcceptsExpiresWithPush(t *testing.T) {
	e := setup(t)
	pushes := &sentPushes{ch: make(chan notification.CreateNotificationRequest, 50)}
	e.svc.notifService = pushes
	worker := e.freeWorker(t, 19.071, 72.871)

	job := e.openJob(t)
	if offeredTo(job) != worker {
		t.Fatalf("first offer went to %v", job.OfferedTo)
	}
	still := e.openJob(t)

	e.exec(t, `UPDATE instant_jobs SET expires_at = now() - interval '1 second' WHERE id = ?`, job.ID.Hex())
	if _, err := e.svc.AdvanceOffers(e.ctx); err != nil {
		t.Fatal(err)
	}
	got := e.job(t, job.ID)
	if got.Status != JobStatusExpired || got.OfferedTo != nil {
		t.Fatalf("after the search ran out: status %s offered to %v", got.Status, got.OfferedTo)
	}
	if out := e.offerOutcome(t, job.ID, worker); out != "expired" {
		t.Fatalf("offer still out: %q", out)
	}
	push := pushes.next(t, "instant_job_expired")
	if push.UserID != job.RecruiterID || push.Metadata["job_id"] != job.ID.Hex() || push.Link != "/instant-milega?mode=hire" {
		t.Fatalf("push: %+v", push)
	}
	if want := "Nobody was free for your House cleaning booking. Book again to try now."; push.Message != want {
		t.Fatalf("push message %q, want %q", push.Message, want)
	}
	if s := e.job(t, still.ID).Status; s != JobStatusDispatching {
		t.Fatalf("a booking still searching became %s", s)
	}
}

// Times: every 30 minutes from 8 am to 8 pm India time, 1 hour to 3 days ahead; 3 waiting at most;
// listed soonest first; cancelling one is free
func TestScheduleRules(t *testing.T) {
	e := setup(t)
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 500)

	for name, at := range map[string]time.Time{
		"before 8 am":     tomorrowAt(7, 30),
		"after 8 pm":      tomorrowAt(20, 30),
		"not on the half": tomorrowAt(10, 15),
		"too soon":        time.Now().Add(20 * time.Minute),
		"too far":         tomorrowAt(10, 0).AddDate(0, 0, 3),
		"in the past":     time.Now().Add(-2 * time.Hour),
	} {
		if _, err := e.schedule(hirer, at); apperr.CodeOf(err) != "INSTANT_SCHEDULE_INVALID" {
			t.Errorf("%s: got %v, want INSTANT_SCHEDULE_INVALID", name, err)
		}
	}

	var ids []primitive.ObjectID
	for _, at := range []time.Time{tomorrowAt(20, 0), tomorrowAt(8, 0), tomorrowAt(12, 30)} {
		job, err := e.schedule(hirer, at)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, job.ID)
	}
	if _, err := e.schedule(hirer, tomorrowAt(15, 0)); !errors.Is(err, ErrTooManyScheduled) {
		t.Fatalf("a 4th scheduled booking: %v", err)
	}

	list, err := e.svc.ScheduledBookings(e.ctx, hirer)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || list[0].ID != ids[1] || list[1].ID != ids[2] || list[2].ID != ids[0] {
		t.Fatalf("scheduled list not soonest first: %d items", len(list))
	}

	cancelled, err := e.svc.CancelSpotJob(e.ctx, hirer, ids[0])
	if err != nil || cancelled.Status != JobStatusCancelled {
		t.Fatalf("cancelling a scheduled booking: %v", err)
	}
	if _, err := e.schedule(hirer, tomorrowAt(15, 0)); err != nil {
		t.Fatalf("scheduling again after a cancel: %v", err)
	}
	if main, _ := e.balances(t, hirer, primitive.NewObjectID()); main != 500 {
		t.Fatalf("hirer wallet moved: %.2f", main)
	}
}
