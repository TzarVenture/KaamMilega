package instant_work

import (
	"errors"
	"testing"
	"time"

	"km-backend/internal/common/apperr"
	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// bookGroup books n workers for house cleaning in Andheri, paid from the wallet
func (e *env) bookGroup(hirer primitive.ObjectID, n int) (*InstantJob, error) {
	return e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{
		Skill: "house_cleaning", Lat: 19.07, Lng: 72.87, Address: "Andheri East", Workers: n,
	})
}

func (e *env) group(t *testing.T, hirer, id primitive.ObjectID) *BookingGroup {
	t.Helper()
	g, err := e.svc.GetGroup(e.ctx, hirer, id)
	if err != nil {
		t.Fatalf("group %s: %v", id.Hex(), err)
	}
	return g
}

// A booking for 3 workers is 3 normal bookings in one group, each asking a different worker
func TestGroupBookingMakesOneBookingPerWorker(t *testing.T) {
	e := setup(t)
	workers := map[primitive.ObjectID]bool{}
	for i := 0; i < 3; i++ {
		workers[e.freeWorker(t, 19.071, 72.871)] = true
	}
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 1000)

	first, err := e.bookGroup(hirer, 3)
	if err != nil {
		t.Fatal(err)
	}
	if first.GroupID == nil || first.Group == nil || first.Group.WorkersWanted != 3 {
		t.Fatalf("dispatch answer has no group of 3: %+v", first.Group)
	}
	g := e.group(t, hirer, *first.GroupID)
	if g.WorkersWanted != 3 || g.WorkersFound != 0 || g.Status != GroupSearching || len(g.Jobs) != 3 {
		t.Fatalf("group: wanted %d found %d status %s jobs %d", g.WorkersWanted, g.WorkersFound, g.Status, len(g.Jobs))
	}
	asked := map[primitive.ObjectID]bool{}
	for _, j := range g.Jobs {
		if j.Status != JobStatusDispatching || j.RequiredWorkers != 1 || j.GroupID == nil || *j.GroupID != g.ID {
			t.Fatalf("child booking: status %s workers %d group %v", j.Status, j.RequiredWorkers, j.GroupID)
		}
		w := offeredTo(&j)
		if !workers[w] || asked[w] {
			t.Fatalf("child %s offered to %v (asked already: %v)", j.ID.Hex(), w, asked[w])
		}
		asked[w] = true
	}

	// The hirer's active booking carries the whole group
	active, err := e.svc.GetActiveJobForRecruiter(e.ctx, hirer)
	if err != nil || active == nil || active.Group == nil || len(active.Group.Jobs) != 3 {
		t.Fatalf("active booking without its group: %v %+v", err, active)
	}
	// So does the by-id view of any part
	if byID, err := e.svc.GetJob(e.ctx, hirer, g.Jobs[2].ID); err != nil || byID.Group == nil || byID.Group.ID != g.ID {
		t.Fatalf("by-id view without its group: %v", err)
	}
	// Someone else can't read the group
	if _, err := e.svc.GetGroup(e.ctx, primitive.NewObjectID(), g.ID); !errors.Is(err, ErrGroupNotFound) {
		t.Fatalf("stranger reading a group: %v", err)
	}
}

// Leaving workers out (old apps) or asking for 1 is the one-worker booking, with no group; 6 is too many
func TestOneWorkerBookingHasNoGroup(t *testing.T) {
	e := setup(t)
	e.freeWorker(t, 19.071, 72.871)
	for _, n := range []int{0, 1} {
		hirer := primitive.NewObjectID()
		e.fund(t, hirer, 500)
		job, err := e.bookGroup(hirer, n)
		if err != nil {
			t.Fatal(err)
		}
		if job.GroupID != nil || job.Group != nil || job.RequiredWorkers != 1 || job.Status != JobStatusDispatching {
			t.Fatalf("workers %d: group %v, status %s", n, job.GroupID, job.Status)
		}
	}
	for _, n := range []int{-1, 6} {
		hirer := primitive.NewObjectID()
		e.fund(t, hirer, 5000)
		if _, err := e.bookGroup(hirer, n); !errors.Is(err, ErrWorkersInvalid) {
			t.Fatalf("workers %d: %v", n, err)
		}
	}
}

// A worker who said no to one place isn't asked about the next one, and a worker who already
// took a place can't take a second one, from the queue or the open list
func TestWorkerNeverHoldsTwoPlacesInOneBooking(t *testing.T) {
	e := setup(t)
	near := e.freeWorker(t, 19.0701, 72.8701)
	far := e.freeWorker(t, 19.075, 72.875)
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 1000)

	first, err := e.bookGroup(hirer, 2)
	if err != nil {
		t.Fatal(err)
	}
	g := e.group(t, hirer, *first.GroupID)
	a, b := g.Jobs[0], g.Jobs[1]
	if offeredTo(&a) != near || offeredTo(&b) != far {
		t.Fatalf("first offers: %v and %v", a.OfferedTo, b.OfferedTo)
	}
	// near says no to A; when far's 60 seconds on B run out, B doesn't go to near
	if err := e.svc.DeclineOffer(e.ctx, near, a.ID); err != nil {
		t.Fatal(err)
	}
	e.runOut(t, b.ID)
	if got := e.job(t, b.ID); offeredTo(got) == near {
		t.Fatal("B was offered to the worker who said no to A")
	}

	// Both places are now open to all. near takes A, finishes it, and can't take B after
	if _, err := e.svc.ClaimSpotGig(e.ctx, near, a.ID); err != nil {
		t.Fatalf("near taking A: %v", err)
	}
	e.exec(t, `UPDATE instant_jobs SET status = 'COMPLETED', completed_at = now() WHERE id = ?`, a.ID.Hex())
	e.exec(t, `UPDATE instant_workers SET is_free_now = true WHERE user_id = ?`, near.Hex())
	if e.sees(t, near, b.ID) {
		t.Fatal("the open list shows near a second place in a booking they're on")
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, near, b.ID); !errors.Is(err, ErrGigUnavailable) {
		t.Fatalf("near taking B as well: %v", err)
	}
	// Another worker can still take B
	if _, err := e.svc.ClaimSpotGig(e.ctx, far, b.ID); err != nil {
		t.Fatalf("far taking B: %v", err)
	}
	if g := e.group(t, hirer, g.ID); g.WorkersFound != 2 || g.Status != GroupFilled {
		t.Fatalf("after both found: found %d status %s", g.WorkersFound, g.Status)
	}
}

// The open list shows one card per booking, not one per place
func TestOpenListShowsABookingOnce(t *testing.T) {
	e := setup(t)
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 1000)
	first, err := e.bookGroup(hirer, 3) // nobody online: every place opens to all
	if err != nil {
		t.Fatal(err)
	}
	worker := e.freeWorker(t, 19.071, 72.871)
	feed, err := e.svc.GetNearbyJobsForCandidate(e.ctx, worker, 72.87, 19.07, 5, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(feed) != 1 || feed[0].GroupID == nil || *feed[0].GroupID != *first.GroupID {
		t.Fatalf("open list has %d cards", len(feed))
	}
}

// none fails if a push of this type was sent (pushes go out in the background, so it waits a little)
func (p *sentPushes) none(t *testing.T, kind string) {
	t.Helper()
	deadline := time.After(500 * time.Millisecond)
	for {
		select {
		case req := <-p.ch:
			if req.Type == kind {
				t.Fatalf("unexpected %s push: %+v", kind, req)
			}
		case <-deadline:
			return
		}
	}
}

// The hirer needs the first hour for every worker in the wallet; cash bookings need nothing
func TestGroupBookingNeedsTheFirstHourForEveryWorker(t *testing.T) {
	e := setup(t)
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 298) // two hours of house cleaning at ₹149

	_, err := e.bookGroup(hirer, 3)
	if apperr.CodeOf(err) != "INSTANT_WALLET_LOW" {
		t.Fatalf("3 workers with money for 2: %v", err)
	}
	if want := "add money to your wallet first: one hour for 3 workers is ₹447"; err.Error() != want {
		t.Fatalf("message %q, want %q", err.Error(), want)
	}
	if _, err := e.bookGroup(hirer, 2); err != nil {
		t.Fatalf("2 workers with money for 2: %v", err)
	}
	cashHirer := primitive.NewObjectID()
	if _, err := e.svc.CreateSpotJob(e.ctx, cashHirer, CreateInstantJobRequest{
		Skill: "house_cleaning", Lat: 19.07, Lng: 72.87, Address: "Andheri East", Workers: 3, PaymentMethod: PaymentCash,
	}); err != nil {
		t.Fatalf("cash booking for 3 with an empty wallet: %v", err)
	}
}

// When the window ends with 2 of 3 found, those 2 carry on, the third place expires, and the
// hirer gets one push for the booking, not one per place
func TestGroupPartlyFilledWhenTheWindowEnds(t *testing.T) {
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
			t.Fatalf("worker %d accepting: %v", i+1, err)
		}
	}
	if g := e.group(t, hirer, g.ID); g.WorkersFound != 2 || g.StillSearching != 1 || g.Status != GroupSearching {
		t.Fatalf("mid-search: found %d searching %d status %s", g.WorkersFound, g.StillSearching, g.Status)
	}

	e.exec(t, `UPDATE instant_jobs SET expires_at = now() - interval '1 second' WHERE group_id = ?`, g.ID.Hex())
	// The hirer's app polling the booking gets there before the background sweep: still one push
	e.group(t, hirer, g.ID)
	if _, err := e.svc.GetActiveJobForRecruiter(e.ctx, hirer); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // a second sweep sends nothing more
		if _, err := e.svc.AdvanceOffers(e.ctx); err != nil {
			t.Fatal(err)
		}
	}
	push := pushes.next(t, "instant_group_search_ended")
	if push.UserID != hirer || push.Title != "2 of 3 workers found" || push.Metadata["group_id"] != g.ID.Hex() {
		t.Fatalf("push: %+v", push)
	}
	if want := "2 of 3 workers are coming for your House cleaning booking. We couldn't find the rest in time."; push.Message != want {
		t.Fatalf("push message %q, want %q", push.Message, want)
	}
	pushes.none(t, "instant_group_search_ended")
	pushes.none(t, "instant_job_expired")

	g = e.group(t, hirer, g.ID)
	if g.Status != GroupPartial || g.WorkersFound != 2 || g.StillSearching != 0 {
		t.Fatalf("after the window: status %s found %d searching %d", g.Status, g.WorkersFound, g.StillSearching)
	}
	want := []JobStatus{JobStatusAccepted, JobStatusAccepted, JobStatusExpired}
	for i, j := range g.Jobs {
		if j.Status != want[i] {
			t.Fatalf("place %d: %s, want %s", i+1, j.Status, want[i])
		}
	}
}

// The hirer can call off one worker's place, or the whole booking; a place already started carries on
func TestCancelOnePlaceOrTheWholeBooking(t *testing.T) {
	e := setup(t)
	w1 := e.freeWorker(t, 19.071, 72.871)
	w2 := e.freeWorker(t, 19.072, 72.872)
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 1000)
	first, err := e.bookGroup(hirer, 3)
	if err != nil {
		t.Fatal(err)
	}
	g := e.group(t, hirer, *first.GroupID)
	a, b, c := g.Jobs[0], g.Jobs[1], g.Jobs[2]
	if _, err := e.svc.ClaimSpotGig(e.ctx, w1, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, w2, b.ID); err != nil {
		t.Fatal(err)
	}

	// One place: the one still searching. The others are untouched.
	if _, err := e.svc.CancelSpotJob(e.ctx, hirer, c.ID); err != nil {
		t.Fatal(err)
	}
	if got := e.group(t, hirer, g.ID); got.Jobs[0].Status != JobStatusAccepted || got.Jobs[1].Status != JobStatusAccepted ||
		got.Jobs[2].Status != JobStatusCancelled || got.WorkersFound != 2 {
		t.Fatalf("after cancelling one place: %s %s %s", got.Jobs[0].Status, got.Jobs[1].Status, got.Jobs[2].Status)
	}

	// Someone else can't call it off
	if _, err := e.svc.CancelGroup(e.ctx, primitive.NewObjectID(), g.ID); !errors.Is(err, ErrGroupNotFound) {
		t.Fatalf("stranger cancelling: %v", err)
	}
	// The whole booking: w1 has started, so only w2's place is called off
	e.exec(t, `UPDATE instant_jobs SET status = 'IN_PROGRESS', started_at = now() WHERE id = ?`, a.ID.Hex())
	got, err := e.svc.CancelGroup(e.ctx, hirer, g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != GroupCancelled || got.Jobs[0].Status != JobStatusInProgress || got.Jobs[1].Status != JobStatusCancelled {
		t.Fatalf("after cancelling the booking: %s, places %s %s", got.Status, got.Jobs[0].Status, got.Jobs[1].Status)
	}
}

// A booking for later for 3 workers counts as one of the 3 the hirer may have waiting, and shows
// as one booking in the list
func TestScheduledGroupCountsAsOneBooking(t *testing.T) {
	e := setup(t)
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 1000)
	at := tomorrowAt(10, 0)
	if _, err := e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{
		Skill: "house_cleaning", Lat: 19.07, Lng: 72.87, Address: "Andheri East", ScheduledAt: &at, Workers: 3,
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := e.schedule(hirer, at); err != nil {
			t.Fatalf("booking for later %d beside a group: %v", i+2, err)
		}
	}
	if _, err := e.schedule(hirer, at); !errors.Is(err, ErrTooManyScheduled) {
		t.Fatalf("a 4th booking for later: %v", err)
	}
	list, err := e.svc.ScheduledBookings(e.ctx, hirer)
	if err != nil {
		t.Fatal(err)
	}
	groups := 0
	for _, j := range list {
		if j.Group != nil {
			groups++
			if j.Group.WorkersWanted != 3 || len(j.Group.Jobs) != 3 || j.Group.Status != GroupScheduled {
				t.Fatalf("scheduled group: %+v", j.Group)
			}
		}
	}
	if len(list) != 3 || groups != 1 {
		t.Fatalf("list has %d bookings, %d groups", len(list), groups)
	}
}

// Book again on a booking for 2 books 2 workers again, asking each of the same workers first
func TestBookAgainCarriesTheWorkers(t *testing.T) {
	e := setup(t)
	w1 := e.freeWorker(t, 19.075, 72.875)
	w2 := e.freeWorker(t, 19.076, 72.876)
	other := e.freeWorker(t, 19.0701, 72.8701) // nearer than both
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 1000)
	e.exec(t, `UPDATE instant_workers SET is_free_now = false WHERE user_id = ?`, other.Hex())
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
	e.exec(t, `UPDATE instant_jobs SET status = 'CLOSED', closed_at = now() WHERE group_id = ?`, g.ID.Hex())
	e.exec(t, `UPDATE instant_workers SET is_free_now = true`)

	again, err := e.svc.BookAgain(e.ctx, hirer, g.Jobs[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.Group == nil || again.Group.WorkersWanted != 2 || again.Group.ID == g.ID {
		t.Fatalf("book again: %+v", again.Group)
	}
	asked := map[primitive.ObjectID]bool{}
	for _, j := range again.Group.Jobs {
		asked[offeredTo(&j)] = true
	}
	if !asked[w1] || !asked[w2] {
		t.Fatalf("book again asked %v, want the same two workers first", asked)
	}
}
