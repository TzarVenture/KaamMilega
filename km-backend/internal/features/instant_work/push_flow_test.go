package instant_work

import (
	"errors"
	"testing"
	"time"

	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func recordPushes(e *env) *sentPushes {
	p := &sentPushes{ch: make(chan notification.CreateNotificationRequest, 100)}
	e.svc.notifService = p
	return p
}

// recordLive collects the hirer's live tracker updates
func recordLive(e *env) chan notification.LiveUpdate {
	ch := make(chan notification.LiveUpdate, 50)
	e.svc.liveOut = func(u notification.LiveUpdate) { ch <- u }
	return ch
}

func nextLive(t *testing.T, ch chan notification.LiveUpdate, status string) notification.LiveUpdate {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case u := <-ch:
			if u.Status == status {
				return u
			}
		case <-deadline:
			t.Fatalf("no %s live update", status)
		}
	}
}

func TestArrivingSoon(t *testing.T) {
	eta := func(m int) *TravelInfo { return &TravelInfo{EtaMinutes: m} }
	cases := []struct {
		dist float64
		eta  *TravelInfo
		want bool
	}{
		{450, nil, true},
		{500, nil, true},
		{600, nil, false},
		{900, eta(2), true},
		{900, eta(3), false},
		{2000, eta(0), false}, // 0 is "unknown", not "here"
	}
	for _, c := range cases {
		if got := arrivingSoon(c.dist, c.eta); got != c.want {
			t.Errorf("dist %v eta %+v: %v, want %v", c.dist, c.eta, got, c.want)
		}
	}
}

// The pin of e.openJob is (19.07, 72.87); 0.001 degrees of latitude is about 111 m
func TestArrivingPushOnceWhenWorkerIsNear(t *testing.T) {
	e := setup(t)
	pushes := recordPushes(e)
	live := recordLive(e)
	job, worker := e.acceptedJob(t)

	e.svc.trackWorker(e.ctx, worker, 19.08, 72.87) // about 1.1 km away
	pushes.none(t, "instant_job_arriving")

	e.svc.trackWorker(e.ctx, worker, 19.073, 72.87) // about 330 m
	p := pushes.next(t, "instant_job_arriving")
	if p.UserID != job.RecruiterID || p.Metadata["job_id"] != job.ID.Hex() || p.Metadata["msg"] != "arriving" {
		t.Fatalf("arriving push %+v", p)
	}
	if u := nextLive(t, live, notification.LiveArriving); u.HirerID != job.RecruiterID || u.End {
		t.Fatalf("live %+v", u)
	}

	// Once per booking, however many pings follow
	e.svc.trackWorker(e.ctx, worker, 19.071, 72.87)
	pushes.none(t, "instant_job_arriving")
}

func TestBookingPushesAndTrackerFromAcceptToFinish(t *testing.T) {
	e := setup(t)
	pushes := recordPushes(e)
	live := recordLive(e)
	job, worker := e.acceptedJob(t)

	claimed := pushes.next(t, "instant_job_claimed")
	if claimed.UserID != job.RecruiterID || claimed.Metadata["msg"] != "claimed" || claimed.Title != "Ramesh is on the way" {
		t.Fatalf("claimed push %q %v", claimed.Title, claimed.Metadata)
	}
	if u := nextLive(t, live, notification.LiveOnTheWay); u.WorkerFirstName != "Ramesh" || u.JobID != job.ID {
		t.Fatalf("on the way %+v", u)
	}

	if _, err := e.svc.MarkArrived(e.ctx, worker, job.ID, nil); err != nil {
		t.Fatal(err)
	}
	nextLive(t, live, notification.LiveArrived)

	hired, err := e.svc.GetActiveJobForRecruiter(e.ctx, job.RecruiterID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode); err != nil {
		t.Fatal(err)
	}
	nextLive(t, live, notification.LiveStarted)

	if _, err := e.svc.FinishSpotJob(e.ctx, job.RecruiterID, job.ID); err != nil {
		t.Fatal(err)
	}
	if u := nextLive(t, live, notification.LiveFinished); !u.End {
		t.Fatal("finishing ends the tracker")
	}
	got := map[string]notification.CreateNotificationRequest{}
	deadline := time.After(2 * time.Second)
	for len(got) < 2 {
		select {
		case req := <-pushes.ch:
			if req.Type == "instant_job_finished" || req.Type == "instant_job_paid" {
				got[req.Type] = req
			}
		case <-deadline:
			t.Fatalf("finish pushes: %v", got)
		}
	}
	rate := got["instant_job_finished"]
	if rate.UserID != job.RecruiterID || rate.Metadata["msg"] != "finished_rate" {
		t.Fatalf("hirer finished push %+v", rate)
	}
	paid := got["instant_job_paid"]
	if paid.UserID != worker || paid.Title != "Kaam finished, you've been paid" {
		t.Fatalf("worker finished push %q", paid.Title)
	}
}

// A hirer calling off a booking whose offer is still ringing tells that worker, on the offer's tag
func TestCancelWhileOfferRingingTellsTheWorker(t *testing.T) {
	e := setup(t)
	pushes := recordPushes(e)
	worker := e.freeWorker(t, 19.071, 72.871)
	job := e.openJob(t)
	if offeredTo(job) != worker {
		t.Fatalf("offer went to %v", job.OfferedTo)
	}
	if _, err := e.svc.CancelSpotJob(e.ctx, job.RecruiterID, job.ID); err != nil {
		t.Fatal(err)
	}
	p := pushes.next(t, "instant_job_cancelled")
	if p.UserID != worker || p.Metadata["msg"] != "offer_withdrawn" || p.Metadata["job_id"] != job.ID.Hex() {
		t.Fatalf("withdrawn push %+v", p)
	}
}

func TestCancelAcceptedEndsTracker(t *testing.T) {
	e := setup(t)
	pushes := recordPushes(e)
	live := recordLive(e)
	job, worker := e.acceptedJob(t)
	if _, err := e.svc.CancelSpotJob(e.ctx, job.RecruiterID, job.ID); err != nil {
		t.Fatal(err)
	}
	if u := nextLive(t, live, notification.LiveCancelled); !u.End {
		t.Fatal("a cancel ends the tracker")
	}
	if p := pushes.next(t, "instant_job_cancelled"); p.UserID != worker || p.Title != "Kaam cancelled" {
		t.Fatalf("worker push %+v", p)
	}
}

func TestSOSConfirmsToTheSender(t *testing.T) {
	e := setup(t)
	pushes := recordPushes(e)
	job, worker := e.acceptedJob(t)
	if _, err := e.svc.SendSOS(e.ctx, worker, job.ID, SOSRequest{}); err != nil {
		t.Fatal(err)
	}
	p := pushes.next(t, "instant_job_sos_received")
	if p.UserID != worker || p.Metadata["job_id"] != job.ID.Hex() {
		t.Fatalf("sos push %+v", p)
	}
}

// A replacement worker gets their own "almost there" alert
func TestArrivingPushAgainForReplacementWorker(t *testing.T) {
	e := setup(t)
	pushes := recordPushes(e)
	job, first := e.acceptedJob(t)
	e.svc.trackWorker(e.ctx, first, 19.071, 72.87)
	pushes.next(t, "instant_job_arriving")
	if _, err := e.svc.WithdrawJob(e.ctx, first, job.ID); err != nil {
		t.Fatal(err)
	}
	second := primitive.NewObjectID()
	e.passWithCredits(t, second, passQuota)
	e.exec(t, `UPDATE instant_jobs SET offered_to = ?, offer_expires_at = now() + interval '1 minute' WHERE id = ?`, second.Hex(), job.ID.Hex())
	if _, err := e.svc.ClaimSpotGig(e.ctx, second, job.ID); err != nil {
		t.Fatal(err)
	}
	e.svc.trackWorker(e.ctx, second, 19.071, 72.87)
	if p := pushes.next(t, "instant_job_arriving"); p.Metadata["job_id"] != job.ID.Hex() {
		t.Fatalf("second arriving push %+v", p)
	}
}

// The tracker is started at accept; a booking still searching (which could end without the
// tracker hearing) is refused
func TestLiveActivityOnlyForAcceptedBookings(t *testing.T) {
	e := setup(t)
	open := e.openJob(t)
	req := LiveActivityTokenRequest{ActivityToken: "abcdef0123456789abcdef", DeviceToken: "fcm-token-aaaaaaaaaaaaaaaaaaaa"}
	if err := e.svc.RegisterLiveActivity(e.ctx, open.RecruiterID, open.ID, req); !errors.Is(err, ErrJobWrongState) {
		t.Fatalf("searching booking: %v", err)
	}
	job, worker := e.acceptedJob(t)
	if err := e.svc.RegisterLiveActivity(e.ctx, worker, job.ID, req); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("the worker is not the hirer: %v", err)
	}
}
