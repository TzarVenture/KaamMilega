package instant_work

import (
	"errors"
	"strings"
	"testing"

	"km-backend/internal/common/apperr"
	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// The worker taps "I've arrived" once they reach the address: the booking stays ACCEPTED, the hirer
// sees arrived_at, and a second tap changes nothing
func TestWorkerArrived(t *testing.T) {
	e := setup(t)
	job, worker := e.acceptedJob(t)

	arrived, err := e.svc.MarkArrived(e.ctx, worker, job.ID, nil)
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

	again, err := e.svc.MarkArrived(e.ctx, worker, job.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !again.ArrivedAt.Equal(*arrived.ArrivedAt) {
		t.Fatalf("second tap moved the time: %v -> %v", arrived.ArrivedAt, again.ArrivedAt)
	}

	// Someone else's booking looks like no booking at all
	if _, err := e.svc.MarkArrived(e.ctx, primitive.NewObjectID(), job.ID, nil); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("stranger: %v", err)
	}

	// Once the kaam has started, arriving is over
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.MarkArrived(e.ctx, worker, job.ID, nil); !errors.Is(err, ErrJobWrongState) {
		t.Fatalf("after start: %v", err)
	}

	// Nobody can arrive at a booking no worker has accepted
	open := e.openJob(t)
	if _, err := e.svc.MarkArrived(e.ctx, worker, open.ID, nil); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("open booking: %v", err)
	}
}

// The pin of e.openJob is (19.07, 72.87). 0.001 degrees of latitude is about 111 m.
func at(lat, lng float64) *ArrivalGPS { return &ArrivalGPS{Lat: &lat, Lng: &lng} }

// New apps send the worker's position: more than 200 m from the pin is refused with the distance,
// within 200 m is saved as a verified arrival
func TestArrivalCheckedByGPS(t *testing.T) {
	e := setup(t)
	pushes := &sentPushes{ch: make(chan notification.CreateNotificationRequest, 50)}
	e.svc.notifService = pushes
	job, worker := e.acceptedJob(t)

	_, err := e.svc.MarkArrived(e.ctx, worker, job.ID, at(19.078, 72.87))
	if apperr.CodeOf(err) != "INSTANT_TOO_FAR" || !strings.Contains(err.Error(), "You're 89") {
		t.Fatalf("890 m away: %v", err)
	}
	var tooFar *TooFarError
	if !errors.As(err, &tooFar) || tooFar.DistanceM < 880 || tooFar.DistanceM > 900 {
		t.Fatalf("distance on the error: %+v", tooFar)
	}
	if j := e.job(t, job.ID); j.ArrivedAt != nil {
		t.Fatal("a refused arrival was saved")
	}

	acc := 12.0
	gps := at(19.071, 72.87)
	gps.AccuracyM = &acc
	arrived, err := e.svc.MarkArrived(e.ctx, worker, job.ID, gps)
	if err != nil {
		t.Fatal(err)
	}
	a := arrived.Arrival
	if arrived.ArrivedAt == nil || a == nil || !a.Verified || a.DistanceM == nil || *a.DistanceM < 100 || *a.DistanceM > 120 ||
		a.Lat == nil || *a.Lat != 19.071 || a.AccuracyM == nil || *a.AccuracyM != 12 {
		t.Fatalf("arrival: %+v", a)
	}
	push := pushes.next(t, "instant_job_arrived")
	if !strings.Contains(push.Message, "location verified") || push.Metadata["job_id"] != job.ID.Hex() || push.Metadata["screen"] != "booking" {
		t.Fatalf("push: %q %v", push.Message, push.Metadata)
	}

	// The hirer's views show it too
	hired, err := e.svc.GetJob(e.ctx, job.RecruiterID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if hired.Arrival == nil || !hired.Arrival.Verified || hired.PhotoCount == nil || *hired.PhotoCount != 0 {
		t.Fatalf("hirer's view: %+v %v", hired.Arrival, hired.PhotoCount)
	}
}

// Old apps send no position: the arrival is accepted as before but not verified
func TestArrivalWithoutGPSIsUnverified(t *testing.T) {
	e := setup(t)
	pushes := &sentPushes{ch: make(chan notification.CreateNotificationRequest, 50)}
	e.svc.notifService = pushes
	job, worker := e.acceptedJob(t)
	arrived, err := e.svc.MarkArrived(e.ctx, worker, job.ID, &ArrivalGPS{})
	if err != nil {
		t.Fatal(err)
	}
	if arrived.ArrivedAt == nil || arrived.Arrival == nil || arrived.Arrival.Verified || arrived.Arrival.DistanceM != nil {
		t.Fatalf("arrival: %+v", arrived.Arrival)
	}
	if push := pushes.next(t, "instant_job_arrived"); strings.Contains(push.Message, "verified") {
		t.Fatalf("push: %q", push.Message)
	}

	// Half a position, or one that isn't on Earth, is a bad request
	lat := 19.07
	other, w2 := e.acceptedJob(t)
	if _, err := e.svc.MarkArrived(e.ctx, w2, other.ID, &ArrivalGPS{Lat: &lat}); !errors.Is(err, ErrInvalidLocation) {
		t.Fatalf("lat only: %v", err)
	}
	if _, err := e.svc.MarkArrived(e.ctx, w2, other.ID, at(119, 72.87)); !errors.Is(err, ErrInvalidLocation) {
		t.Fatalf("lat 119: %v", err)
	}
}

// A worker who backs out after arriving takes their arrival with them: the next worker starts unverified
func TestArrivalClearedWhenWorkerWithdraws(t *testing.T) {
	e := setup(t)
	job, worker := e.acceptedJob(t)
	if _, err := e.svc.MarkArrived(e.ctx, worker, job.ID, at(19.0701, 72.87)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.WithdrawJob(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	if j := e.job(t, job.ID); j.ArrivedAt != nil || j.Arrival != nil {
		t.Fatalf("after withdraw: %v %+v", j.ArrivedAt, j.Arrival)
	}
}

// A rough GPS fix (accuracy over 100 m) can't prove where the worker is: the arrival is taken but
// not shown as verified
func TestRoughGPSArrivalIsUnverified(t *testing.T) {
	e := setup(t)
	job, worker := e.acceptedJob(t)
	acc := 1500.0
	gps := at(19.0705, 72.87)
	gps.AccuracyM = &acc
	arrived, err := e.svc.MarkArrived(e.ctx, worker, job.ID, gps)
	if err != nil {
		t.Fatal(err)
	}
	if a := arrived.Arrival; a == nil || a.Verified || a.DistanceM == nil || a.AccuracyM == nil || *a.AccuracyM != 1500 {
		t.Fatalf("arrival: %+v", a)
	}
}
