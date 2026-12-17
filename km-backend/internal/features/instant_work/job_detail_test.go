package instant_work

import (
	"context"
	"errors"
	"testing"
	"time"

	"km-backend/internal/features/user"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// One booking by its id (gap G14), for the hirer and the worker on it
func TestBookingByIDOnlyForItsTwoSides(t *testing.T) {
	e := setup(t)
	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)
	job := e.openJob(t)
	hirer := job.RecruiterID

	// Before anyone accepts, only the hirer can open it
	got, err := e.svc.GetJob(e.ctx, hirer, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != job.ID || got.Status != JobStatusDispatching {
		t.Fatalf("hirer got %v %s, want %v DISPATCHING", got.ID, got.Status, job.ID)
	}
	if _, err := e.svc.GetJob(e.ctx, worker, job.ID); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("worker before accepting: err = %v, want ErrJobNotFound", err)
	}

	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	got, err = e.svc.GetJob(e.ctx, worker, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != JobStatusAccepted {
		t.Fatalf("worker got status %s, want ACCEPTED", got.Status)
	}

	// Anyone else, and an id that doesn't exist, look the same: not found
	if _, err := e.svc.GetJob(e.ctx, primitive.NewObjectID(), job.ID); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("stranger: err = %v, want ErrJobNotFound", err)
	}
	if _, err := e.svc.GetJob(e.ctx, hirer, primitive.NewObjectID()); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("unknown id: err = %v, want ErrJobNotFound", err)
	}
}

// Codes show only to the hirer and only while they are needed; phone numbers only while the worker
// is on the way or working. An ended booking carries neither, but does carry the bill.
func TestBookingByIDCodesAndPhonesFollowTheStage(t *testing.T) {
	e := setup(t)
	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)
	job := e.openJob(t)
	hirer := job.RecruiterID
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	view := func(user primitive.ObjectID) *InstantJob {
		t.Helper()
		j, err := e.svc.GetJob(e.ctx, user, job.ID)
		if err != nil {
			t.Fatal(err)
		}
		return j
	}

	// On the way: the hirer has the start code and the worker's number; the worker has the hirer's
	h, w := view(hirer), view(worker)
	if h.Codes == nil || h.Codes.StartCode == "" || h.Codes.EndCode != "" {
		t.Fatalf("hirer codes while ACCEPTED = %+v, want the start code only", h.Codes)
	}
	if h.CandidateMobile == "" || w.RecruiterMobile == "" {
		t.Fatalf("numbers while ACCEPTED: hirer sees %q, worker sees %q; want both", h.CandidateMobile, w.RecruiterMobile)
	}
	if w.Codes != nil {
		t.Fatalf("worker got codes %+v, want none", w.Codes)
	}
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, h.Codes.StartCode); err != nil {
		t.Fatal(err)
	}

	// Working: the end code replaces the start code
	h = view(hirer)
	if h.Codes == nil || h.Codes.EndCode == "" || h.Codes.StartCode != "" {
		t.Fatalf("hirer codes while IN_PROGRESS = %+v, want the end code only", h.Codes)
	}
	if _, err := e.svc.CompleteSpotJob(e.ctx, worker, job.ID, h.Codes.EndCode); err != nil {
		t.Fatal(err)
	}

	// Ended: the bill, no codes, no numbers, for both
	for _, side := range []struct {
		name string
		id   primitive.ObjectID
	}{{"hirer", hirer}, {"worker", worker}} {
		j := view(side.id)
		if j.Status != JobStatusClosed && j.Status != JobStatusCompleted {
			t.Fatalf("%s: status %s, want CLOSED or COMPLETED", side.name, j.Status)
		}
		if j.Codes != nil || j.CandidateMobile != "" || j.RecruiterMobile != "" {
			t.Fatalf("%s after the end: codes %+v, numbers %q %q; want none", side.name, j.Codes, j.CandidateMobile, j.RecruiterMobile)
		}
		if j.Amount <= 0 || j.BilledMinutes <= 0 {
			t.Fatalf("%s: amount %v for %d minutes, want the bill", side.name, j.Amount, j.BilledMinutes)
		}
	}
}

// A member with a photo and an approved, in-date police certificate
type checkedUsers struct{ user.UserRepository }

func (checkedUsers) FindUserByID(ctx context.Context, id string) (*user.User, error) {
	return &user.User{
		Name: "Sunita Devi", Mobile: "9000000001", VerificationStatus: "verified", ProfileImage: "https://cdn.example/sunita.jpg",
		PoliceVerification: &user.PoliceVerification{Status: user.PoliceStatusApproved, ExpiresAt: time.Now().AddDate(1, 0, 0)},
	}, nil
}

// A member rated 5 stars on their general profile
type profileStarUsers struct{ user.UserRepository }

func (profileStarUsers) FindUserByID(ctx context.Context, id string) (*user.User, error) {
	return &user.User{Name: "Sunita Devi", VerificationStatus: "verified", RatingAverage: 5, RatingCount: 100}, nil
}

// Top rated on the worker card comes from Instant Milega ratings, not the general profile rating
func TestWorkerCardTopRatedFromInstantRatings(t *testing.T) {
	e := setup(t)
	e.svc.userRepo = profileStarUsers{}
	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)
	job := e.openJob(t)
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	card := func() []string {
		got, err := e.svc.GetJob(e.ctx, job.RecruiterID, job.ID)
		if err != nil || got.WorkerProfile == nil {
			t.Fatalf("card: %v", err)
		}
		return got.WorkerProfile.Badges
	}
	if b := card(); user.HasBadge(b, user.BadgeTopRated) {
		t.Fatalf("badges %v: top_rated from the profile rating", b)
	}
	// Past Instant kaam, all rated 5 (copies of this booking, closed)
	for i := 0; i < user.TopRatedMinReviews; i++ {
		e.exec(t, `INSERT INTO instant_jobs SELECT (jsonb_populate_record(NULL::instant_jobs,
			to_jsonb(j) || jsonb_build_object('id', ?::text, 'status', 'CLOSED', 'rating', 5))).* FROM instant_jobs j WHERE j.id = ?`,
			primitive.NewObjectID().Hex(), job.ID.Hex())
	}
	e.svc.cards = ttlCache[cardKey, *WorkerProfile]{} // the card is reused for 30 s
	if b := card(); !user.HasBadge(b, user.BadgeTopRated) {
		t.Fatalf("badges %v: want top_rated from %d Instant 5-star ratings", b, user.TopRatedMinReviews)
	}
}

// Gap G3: once a worker accepts, the hirer sees who is coming: photo, Instant rating, kaam done
// and the police-checked badge. The worker's own view and an unaccepted booking have no card.
func TestHirerSeesWorkerCard(t *testing.T) {
	e := setup(t)
	e.svc.userRepo = checkedUsers{}
	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)
	e.exec(t, `INSERT INTO instant_workers (id, user_id, rating, total_gigs) VALUES (?, ?, 4.8, 12)
		ON CONFLICT (user_id) DO UPDATE SET rating = 4.8, total_gigs = 12`, primitive.NewObjectID().Hex(), worker.Hex())
	job := e.openJob(t)
	hirer := job.RecruiterID

	if got, _ := e.svc.GetJob(e.ctx, hirer, job.ID); got.WorkerProfile != nil {
		t.Fatalf("before accepting: worker card %+v, want none", got.WorkerProfile)
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}

	active, err := e.svc.GetActiveJobForRecruiter(e.ctx, hirer)
	if err != nil {
		t.Fatal(err)
	}
	byID, err := e.svc.GetJob(e.ctx, hirer, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	for name, j := range map[string]*InstantJob{"active job": active, "by id": byID} {
		p := j.WorkerProfile
		if p == nil {
			t.Fatalf("%s: no worker card", name)
		}
		if p.Avatar != "https://cdn.example/sunita.jpg" || p.Rating != 4.8 || p.KaamDone != 12 {
			t.Fatalf("%s: card %+v, want the photo, 4.8 and 12 kaam", name, p)
		}
		if !user.HasBadge(p.Badges, user.BadgePoliceChecked) {
			t.Fatalf("%s: badges %v, want police_checked", name, p.Badges)
		}
	}

	if w, _ := e.svc.GetJob(e.ctx, worker, job.ID); w.WorkerProfile != nil {
		t.Fatalf("worker's own view has a card %+v, want none", w.WorkerProfile)
	}
}

type downUsers struct{ user.UserRepository }

func (downUsers) FindUserByID(ctx context.Context, id string) (*user.User, error) {
	return nil, errors.New("user store unreachable")
}

// With nothing known about the worker, the card is left out (the app shows the first letter)
// rather than sent empty, which would make an experienced worker look brand new
func TestWorkerCardLeftOutWhenNothingIsKnown(t *testing.T) {
	e := setup(t)
	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)
	job := e.openJob(t)
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `DELETE FROM instant_workers WHERE user_id = ?`, worker.Hex())
	e.svc.userRepo = downUsers{}
	got, err := e.svc.GetJob(e.ctx, job.RecruiterID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.WorkerProfile != nil {
		t.Fatalf("card %+v, want none", got.WorkerProfile)
	}
}

// A booking nobody accepted in time reads as expired, not as still looking
func TestBookingByIDShowsExpiry(t *testing.T) {
	e := setup(t)
	job := e.openJob(t)
	e.exec(t, `UPDATE instant_jobs SET expires_at = now() - interval '1 minute' WHERE id = ?`, job.ID.Hex())
	got, err := e.svc.GetJob(e.ctx, job.RecruiterID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != JobStatusExpired {
		t.Fatalf("status %s, want EXPIRED", got.Status)
	}
}
