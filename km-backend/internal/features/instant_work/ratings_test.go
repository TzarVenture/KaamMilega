package instant_work

import (
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// ratedKaam runs one booking through to paid and has its hirer rate the worker. A stars of 0
// leaves it unrated.
func (e *env) ratedKaam(t *testing.T, worker primitive.ObjectID, hirerName string, stars int, comment string) *InstantJob {
	t.Helper()
	job := e.openJob(t)
	e.exec(t, `UPDATE instant_jobs SET recruiter_name = ? WHERE id = ?`, hirerName, job.ID.Hex())
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	hired, _ := e.svc.GetActiveJobForRecruiter(e.ctx, job.RecruiterID)
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode); err != nil {
		t.Fatal(err)
	}
	hired, _ = e.svc.GetActiveJobForRecruiter(e.ctx, job.RecruiterID)
	if _, err := e.svc.CompleteSpotJob(e.ctx, worker, job.ID, hired.Codes.EndCode); err != nil {
		t.Fatal(err)
	}
	if stars > 0 {
		if _, err := e.svc.RateGig(e.ctx, job.RecruiterID, job.ID, stars, comment); err != nil {
			t.Fatal(err)
		}
	}
	return job
}

// The worker sees their own ratings: the average and count the hirer sees on their card, how many
// of each star, and each review newest first with the hirer's first name, a page at a time
func TestWorkerRatings(t *testing.T) {
	e := setup(t)
	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)

	first := e.ratedKaam(t, worker, "Priya Sharma", 5, "On time")
	e.ratedKaam(t, worker, "Anil", 0, "") // finished but not rated: not a review
	second := e.ratedKaam(t, worker, "Meena Rao", 4, "")
	third := e.ratedKaam(t, worker, "Ravi Kumar", 5, "Skilled")
	// Ratings are listed by when they were given, not when the booking was made
	e.exec(t, `UPDATE instant_jobs SET rated_at = now() - interval '3 hours' WHERE id = ?`, first.ID.Hex())
	e.exec(t, `UPDATE instant_jobs SET rated_at = now() - interval '2 hours' WHERE id = ?`, third.ID.Hex())
	e.exec(t, `UPDATE instant_jobs SET rated_at = now() - interval '1 hour' WHERE id = ?`, second.ID.Hex())

	// Someone else's rating never shows
	other := primitive.NewObjectID()
	e.passWithCredits(t, other, passQuota)
	e.ratedKaam(t, other, "Asha", 1, "Late")

	page, err := e.svc.CandidateRatings(e.ctx, worker, nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	if page.Average != 4.67 || page.Count != 3 {
		t.Fatalf("summary: average %.2f count %d", page.Average, page.Count)
	}
	if page.Stars != (StarCounts{Five: 2, Four: 1}) {
		t.Fatalf("stars: %+v", page.Stars)
	}
	if len(page.Items) != 2 || page.NextBefore == "" {
		t.Fatalf("first page: %d items, next %q", len(page.Items), page.NextBefore)
	}
	got := page.Items[0]
	if got.JobID != second.ID || got.Rating != 4 || got.Comment != "" || got.HirerName != "Meena" ||
		got.ServiceName != "House cleaning" || got.RatedAt.IsZero() {
		t.Fatalf("newest review: %+v", got)
	}
	if page.Items[1].JobID != third.ID || page.Items[1].Comment != "Skilled" || page.Items[1].HirerName != "Ravi" {
		t.Fatalf("second review: %+v", page.Items[1])
	}

	before, _ := primitive.ObjectIDFromHex(page.NextBefore)
	next, err := e.svc.CandidateRatings(e.ctx, worker, &before, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Items) != 1 || next.Items[0].JobID != first.ID || next.Items[0].HirerName != "Priya" || next.NextBefore != "" {
		t.Fatalf("last page: %+v", next)
	}
	if next.Average != 4.67 || next.Count != 3 {
		t.Fatalf("summary on a later page: %.2f %d", next.Average, next.Count)
	}

	// A worker nobody has rated yet
	none, err := e.svc.CandidateRatings(e.ctx, primitive.NewObjectID(), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if none.Average != 0 || none.Count != 0 || none.Items == nil || len(none.Items) != 0 || none.NextBefore != "" {
		t.Fatalf("no ratings: %+v", none)
	}
}
