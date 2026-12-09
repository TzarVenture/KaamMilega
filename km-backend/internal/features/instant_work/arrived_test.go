package instant_work

import (
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// The worker taps "I've arrived" once they reach the address: the booking stays ACCEPTED, the hirer
// sees arrived_at, and a second tap changes nothing
func TestWorkerArrived(t *testing.T) {
	e := setup(t)
	job, worker := e.acceptedJob(t)

	arrived, err := e.svc.MarkArrived(e.ctx, worker, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if arrived.Status != JobStatusAccepted || arrived.ArrivedAt == nil {
		t.Fatalf("after arrived: status %s arrived_at %v", arrived.Status, arrived.ArrivedAt)
	}
	hired, err := e.svc.GetActiveJobForRecruiter(e.ctx, job.RecruiterID)
	if err != nil {
		t.Fatal(err)
	}
	if hired.ArrivedAt == nil || !hired.ArrivedAt.Equal(*arrived.ArrivedAt) {
		t.Fatalf("hirer's view: %v", hired.ArrivedAt)
	}

	again, err := e.svc.MarkArrived(e.ctx, worker, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !again.ArrivedAt.Equal(*arrived.ArrivedAt) {
		t.Fatalf("second tap moved the time: %v -> %v", arrived.ArrivedAt, again.ArrivedAt)
	}

	// Someone else's booking looks like no booking at all
	if _, err := e.svc.MarkArrived(e.ctx, primitive.NewObjectID(), job.ID); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("stranger: %v", err)
	}

	// Once the kaam has started, arriving is over
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.MarkArrived(e.ctx, worker, job.ID); !errors.Is(err, ErrJobWrongState) {
		t.Fatalf("after start: %v", err)
	}

	// Nobody can arrive at a booking no worker has accepted
	open := e.openJob(t)
	if _, err := e.svc.MarkArrived(e.ctx, worker, open.ID); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("open booking: %v", err)
	}
}
