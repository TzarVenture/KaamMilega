package instant_work

import (
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// freeWorker is a worker with a pass who has gone free for house cleaning at (lat, lng)
func (e *env) freeWorker(t *testing.T, lat, lng float64) primitive.ObjectID {
	t.Helper()
	w := primitive.NewObjectID()
	e.passWithCredits(t, w, passQuota)
	if _, err := e.svc.ToggleAvailability(e.ctx, w, ToggleAvailabilityRequest{IsFreeNow: true, Skill: "house_cleaning", Lat: lat, Lng: lng}); err != nil {
		t.Fatal(err)
	}
	return w
}

// A worker without KYC can't go online; going offline still works
func TestGoingOnlineNeedsVerification(t *testing.T) {
	e := setup(t)
	w := primitive.NewObjectID()
	e.passWithCredits(t, w, passQuota)
	unverifiedUsers.Store(w.Hex(), true)
	t.Cleanup(func() { unverifiedUsers.Delete(w.Hex()) })

	_, err := e.svc.ToggleAvailability(e.ctx, w, ToggleAvailabilityRequest{IsFreeNow: true, Skill: "house_cleaning", Lat: 19.07, Lng: 72.87})
	if !errors.Is(err, ErrVerificationRequired) {
		t.Fatalf("unverified going online: %v", err)
	}
	if _, err := e.svc.ToggleAvailability(e.ctx, w, ToggleAvailabilityRequest{IsFreeNow: false}); err != nil {
		t.Fatalf("going offline: %v", err)
	}
	unverifiedUsers.Delete(w.Hex())
	if _, err := e.svc.ToggleAvailability(e.ctx, w, ToggleAvailabilityRequest{IsFreeNow: true, Skill: "house_cleaning", Lat: 19.07, Lng: 72.87}); err != nil {
		t.Fatalf("verified going online: %v", err)
	}
}

// An open booking can only be taken by a worker with its service, inside its search radius
func TestClaimChecksServiceAndDistance(t *testing.T) {
	e := setup(t)
	job := e.openJob(t)
	e.exec(t, `UPDATE instant_jobs SET offer_mode = 'open', offered_to = NULL WHERE id = ?`, job.ID.Hex())

	other := primitive.NewObjectID()
	e.passWithCredits(t, other, passQuota)
	e.exec(t, `UPDATE instant_workers SET active_skill = 'laundry_ironing' WHERE user_id = ?`, other.Hex())
	far := primitive.NewObjectID()
	e.passWithCredits(t, far, passQuota)
	e.exec(t, `UPDATE instant_workers SET location = ST_SetSRID(ST_MakePoint(73.85, 18.52), 4326)::geography WHERE user_id = ?`, far.Hex())
	stranger := primitive.NewObjectID() // no worker profile at all
	e.fund(t, stranger, 99)
	if _, _, _, err := e.svc.PurchasePassWithWallet(e.ctx, stranger, ""); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `DELETE FROM instant_workers WHERE user_id = ?`, stranger.Hex())

	for name, w := range map[string]primitive.ObjectID{"other service": other, "far away": far, "no profile": stranger} {
		if _, err := e.svc.ClaimSpotGig(e.ctx, w, job.ID); !errors.Is(err, ErrClaimNotEligible) {
			t.Errorf("%s: got %v, want ErrClaimNotEligible", name, err)
		}
	}
	near := primitive.NewObjectID()
	e.passWithCredits(t, near, passQuota)
	if _, err := e.svc.ClaimSpotGig(e.ctx, near, job.ID); err != nil {
		t.Fatalf("a nearby worker with the service: %v", err)
	}
}

func (e *env) job(t *testing.T, id primitive.ObjectID) *InstantJob {
	t.Helper()
	j, err := e.repo.GetJobByID(e.ctx, id)
	if err != nil || j == nil {
		t.Fatalf("job %s: %v", id.Hex(), err)
	}
	return j
}

// runOut ends the live offer's 60 seconds and lets the background worker move it on
func (e *env) runOut(t *testing.T, id primitive.ObjectID) {
	t.Helper()
	e.exec(t, `UPDATE instant_jobs SET offer_expires_at = now() - interval '1 second' WHERE id = ?`, id.Hex())
	if _, err := e.svc.AdvanceOffers(e.ctx); err != nil {
		t.Fatal(err)
	}
}

func (e *env) offerOutcome(t *testing.T, jobID, workerID primitive.ObjectID) string {
	t.Helper()
	var out []string
	if err := e.pg.DB.Raw(`SELECT outcome FROM instant_job_offers WHERE job_id = ? AND worker_id = ?`, jobID.Hex(), workerID.Hex()).Scan(&out).Error; err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		return ""
	}
	return out[0]
}

func offeredTo(j *InstantJob) primitive.ObjectID {
	if j.OfferedTo == nil {
		return primitive.NilObjectID
	}
	return *j.OfferedTo
}

func (e *env) sees(t *testing.T, worker primitive.ObjectID, jobID primitive.ObjectID) bool {
	t.Helper()
	feed, err := e.svc.GetNearbyJobsForCandidate(e.ctx, worker, 72.87, 19.07, 5, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range feed {
		if j.ID == jobID {
			return true
		}
	}
	return false
}

func TestOfferGoesToNearestWorkerOneAtATime(t *testing.T) {
	e := setup(t)
	near := e.freeWorker(t, 19.071, 72.871)
	far := e.freeWorker(t, 19.09, 72.89)

	job := e.openJob(t)
	if job.OfferMode != offerModeQueue || job.OffersMade != 1 || offeredTo(job) != near || job.OfferExpiresAt == nil {
		t.Fatalf("first offer: mode %s, made %d, to %v", job.OfferMode, job.OffersMade, job.OfferedTo)
	}

	// Only the worker holding the offer sees it and can take it
	if !e.sees(t, near, job.ID) || e.sees(t, far, job.ID) {
		t.Fatal("feed shows the offer to the wrong worker")
	}
	if st, _ := e.svc.GetCandidateStatus(e.ctx, near); st.CurrentOffer == nil || st.CurrentOffer.ID != job.ID || st.CurrentOffer.RecruiterMobile != "" {
		t.Fatalf("offered worker's status: %+v", st.CurrentOffer)
	}
	if st, _ := e.svc.GetCandidateStatus(e.ctx, far); st.CurrentOffer != nil {
		t.Fatal("the other worker has an offer")
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, far, job.ID); !errors.Is(err, ErrGigUnavailable) {
		t.Fatalf("other worker taking a booking offered to someone else: %v", err)
	}

	// 60 seconds pass: the next worker gets it, the first can no longer take it
	e.runOut(t, job.ID)
	j := e.job(t, job.ID)
	if offeredTo(j) != far || j.OffersMade != 2 || e.offerOutcome(t, job.ID, near) != "expired" {
		t.Fatalf("after the first offer ran out: to %v, made %d", j.OfferedTo, j.OffersMade)
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, near, job.ID); !errors.Is(err, ErrGigUnavailable) {
		t.Fatalf("taking an offer that ran out: %v", err)
	}

	// The second worker accepts in time
	claimed, err := e.svc.ClaimSpotGig(e.ctx, far, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if claimed.Status != JobStatusAccepted || claimed.OfferedTo != nil || e.offerOutcome(t, job.ID, far) != "accepted" {
		t.Fatalf("accepted offer: %s, offered to %v", claimed.Status, claimed.OfferedTo)
	}
	if st, _ := e.svc.GetCandidateStatus(e.ctx, far); st.CurrentOffer != nil {
		t.Fatal("accepted booking still shows as an offer")
	}
}

func TestDeclineMovesOnAndOpensWhenNobodyIsLeft(t *testing.T) {
	e := setup(t)
	a := e.freeWorker(t, 19.071, 72.871)
	b := e.freeWorker(t, 19.075, 72.875)
	job := e.openJob(t)
	if offeredTo(job) != a {
		t.Fatalf("first offer to %v", job.OfferedTo)
	}

	if err := e.svc.DeclineOffer(e.ctx, b, job.ID); !errors.Is(err, ErrOfferGone) {
		t.Fatalf("declining someone else's offer: %v", err)
	}
	if err := e.svc.DeclineOffer(e.ctx, a, job.ID); err != nil {
		t.Fatal(err)
	}
	if j := e.job(t, job.ID); offeredTo(j) != b || e.offerOutcome(t, job.ID, a) != "declined" {
		t.Fatalf("after declining: to %v", j.OfferedTo)
	}
	if err := e.svc.DeclineOffer(e.ctx, a, job.ID); !errors.Is(err, ErrOfferGone) {
		t.Fatalf("declining twice: %v", err)
	}

	// The last free worker lets it run out: nobody new is left, so it opens to everyone
	e.runOut(t, job.ID)
	j := e.job(t, job.ID)
	if j.OfferMode != offerModeOpen || j.OfferedTo != nil || j.OffersMade != 2 {
		t.Fatalf("after everyone was offered: mode %s, to %v, made %d", j.OfferMode, j.OfferedTo, j.OffersMade)
	}
	if !e.sees(t, a, job.ID) || !e.sees(t, b, job.ID) {
		t.Fatal("open booking not in the feed")
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, b, job.ID); err != nil {
		t.Fatalf("taking an open booking: %v", err)
	}
}

func TestOpensAfterThreeOffers(t *testing.T) {
	e := setup(t)
	for i := 0; i < maxQueuedOffers+1; i++ {
		e.freeWorker(t, 19.071+float64(i)*0.002, 72.871)
	}
	job := e.openJob(t)
	for i := 1; i < maxQueuedOffers; i++ {
		e.runOut(t, job.ID)
	}
	if j := e.job(t, job.ID); j.OffersMade != maxQueuedOffers || j.OfferMode != offerModeQueue {
		t.Fatalf("before the last offer ran out: made %d, mode %s", j.OffersMade, j.OfferMode)
	}
	e.runOut(t, job.ID)
	if j := e.job(t, job.ID); j.OfferMode != offerModeOpen || j.OffersMade != maxQueuedOffers {
		t.Fatalf("after %d offers: mode %s, made %d", maxQueuedOffers, j.OfferMode, j.OffersMade)
	}
}

func TestOfferOrderAndOneOfferPerWorker(t *testing.T) {
	e := setup(t)
	poorlyRated := e.freeWorker(t, 19.0705, 72.8705)
	e.exec(t, `UPDATE instant_workers SET rating = 2.0 WHERE user_id = ?`, poorlyRated.Hex())
	newWorker := e.freeWorker(t, 19.08, 72.88)

	// Workers rated below 3 go after everyone else, however close; new (unrated) workers don't
	first := e.openJob(t)
	if offeredTo(first) != newWorker {
		t.Fatalf("first offer to %v, want the unrated worker", first.OfferedTo)
	}

	// The unrated worker holds a live offer, so a second booking goes to the other worker
	second := e.openJob(t)
	if offeredTo(second) != poorlyRated {
		t.Fatalf("second booking offered to %v", second.OfferedTo)
	}
	// Nobody is left for a third: it opens straight away
	if third := e.openJob(t); third.OfferMode != offerModeOpen || third.OffersMade != 0 {
		t.Fatalf("third booking: mode %s, made %d", third.OfferMode, third.OffersMade)
	}
}

func TestCancelAndGoingOfflineWithdrawOffers(t *testing.T) {
	e := setup(t)
	a := e.freeWorker(t, 19.071, 72.871)
	b := e.freeWorker(t, 19.075, 72.875)

	// A worker who stops being free passes the offer on at once
	job := e.openJob(t)
	if _, err := e.svc.ToggleAvailability(e.ctx, a, ToggleAvailabilityRequest{IsFreeNow: false}); err != nil {
		t.Fatal(err)
	}
	if j := e.job(t, job.ID); offeredTo(j) != b || e.offerOutcome(t, job.ID, a) != "declined" {
		t.Fatalf("after going offline: to %v", j.OfferedTo)
	}

	// The hirer cancels: the offer is withdrawn and disappears for the worker
	if _, err := e.svc.CancelSpotJob(e.ctx, job.RecruiterID, job.ID); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.svc.GetCandidateStatus(e.ctx, b); st.CurrentOffer != nil || e.offerOutcome(t, job.ID, b) != "withdrawn" {
		t.Fatalf("offer after cancelling: %+v", st.CurrentOffer)
	}
	if n, err := e.svc.AdvanceOffers(e.ctx); err != nil || n != 0 {
		t.Fatalf("background worker picked up a cancelled booking: %d %v", n, err)
	}
}
