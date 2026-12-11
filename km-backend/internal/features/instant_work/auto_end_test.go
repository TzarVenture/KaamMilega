package instant_work

import (
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// A kaam left running: a reminder after 4 hours, then the server ends it an hour later, billed up
// to the reminder (4 hours), not to now. A kaam inside its booked hours is left alone.
func TestForgottenKaamEndsOnItsOwn(t *testing.T) {
	e := setup(t)
	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)
	job := e.openJob(t)
	e.fund(t, job.RecruiterID, 2000)
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	hired, _ := e.svc.GetActiveJobForRecruiter(e.ctx, job.RecruiterID)
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode); err != nil {
		t.Fatal(err)
	}

	// 3 hours in: nothing happens
	e.exec(t, `UPDATE instant_jobs SET started_at = now() - interval '3 hours' WHERE id = ?`, job.ID.Hex())
	if _, err := e.svc.AdvanceOffers(e.ctx); err != nil {
		t.Fatal(err)
	}
	var reminded []bool
	e.pg.DB.Raw(`SELECT reminded_at IS NOT NULL FROM instant_jobs WHERE id = ?`, job.ID.Hex()).Scan(&reminded)
	if len(reminded) != 1 || reminded[0] {
		t.Fatal("reminded after 3 hours")
	}

	// 5 hours in: reminded, still running
	e.exec(t, `UPDATE instant_jobs SET started_at = now() - interval '5 hours' WHERE id = ?`, job.ID.Hex())
	if _, err := e.svc.AdvanceOffers(e.ctx); err != nil {
		t.Fatal(err)
	}
	if s := e.job(t, job.ID).Status; s != JobStatusInProgress {
		t.Fatalf("ended at the reminder: %s", s)
	}

	// An hour after the reminder: ended, billed up to the reminder (4 hours after the start)
	e.exec(t, `UPDATE instant_jobs SET started_at = now() - interval '6 hours', reminded_at = now() - interval '2 hours' WHERE id = ?`, job.ID.Hex())
	if _, err := e.svc.AdvanceOffers(e.ctx); err != nil {
		t.Fatal(err)
	}
	got := e.job(t, job.ID)
	if got.Status != JobStatusClosed || got.BilledMinutes != 240 {
		t.Fatalf("auto-ended: status %s, billed %d min, want CLOSED and 240", got.Status, got.BilledMinutes)
	}
	var auto []bool
	e.pg.DB.Raw(`SELECT auto_ended FROM instant_jobs WHERE id = ?`, job.ID.Hex()).Scan(&auto)
	if len(auto) != 1 || !auto[0] {
		t.Fatal("not marked auto_ended")
	}
}
