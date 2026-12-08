package instant_work

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestHistoryLimit(t *testing.T) {
	for in, want := range map[int]int{-3: 20, 0: 20, 1: 1, 20: 20, 50: 50, 51: 50, 1000: 50} {
		if got := historyLimit(in); got != want {
			t.Errorf("historyLimit(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestFirstName(t *testing.T) {
	for in, want := range map[string]string{"Sunita Devi": "Sunita", "  Ramesh  Kumar ": "Ramesh", "Asha": "Asha", "": "", "   ": ""} {
		if got := firstName(in); got != want {
			t.Errorf("firstName(%q) = %q, want %q", in, got, want)
		}
	}
}

// A history row never carries phone numbers or codes, and each side sees only the other's first name
func TestHistoryItemSides(t *testing.T) {
	now := time.Now()
	job := &InstantJob{
		ID: primitive.NewObjectID(), Status: JobStatusClosed, Skill: "house_cleaning", Address: "Flat 4, Andheri East",
		RecruiterName: "Priya Sharma", RecruiterMobile: "9000000001", CandidateName: "Sunita Devi", CandidateMobile: "9000000002",
		StartCode: "1111", EndCode: "2222", PayRate: 149, DurationHours: 2, StartedAt: &now, EndedAt: &now,
		BilledMinutes: 105, Amount: 260.75, PaidAt: &now, Rating: 4, RatingComment: "On time",
	}
	names := map[string]string{"house_cleaning": "House cleaning"}

	hirer := toHistoryItem(job, historyHirer, names)
	if hirer.WorkerName != "Sunita" || hirer.HirerName != "" || hirer.Address == "" || hirer.ServiceName != "House cleaning" {
		t.Fatalf("hirer row: %+v", hirer)
	}
	worker := toHistoryItem(job, historyWorker, names)
	if worker.HirerName != "Priya" || worker.WorkerName != "" || worker.Address != "" || worker.Amount != 260.75 || worker.Rating != 4 {
		t.Fatalf("worker row: %+v", worker)
	}
	for _, item := range []HistoryItem{hirer, worker} {
		b, _ := json.Marshal(item)
		for _, secret := range []string{"9000000001", "9000000002", "1111", "2222", "Sharma", "Devi", "code", "mobile"} {
			if strings.Contains(string(b), secret) {
				t.Fatalf("history row shows %q: %s", secret, b)
			}
		}
	}

	// A service missing from the rate card keeps its code as the name
	if got := toHistoryItem(&InstantJob{Skill: "old_service"}, historyHirer, names).ServiceName; got != "old_service" {
		t.Fatalf("unknown service name: %q", got)
	}
}

// historyRepo serves history pages from a list kept newest first
type historyRepo struct {
	InstantWorkRepository
	jobs     []InstantJob
	gotLimit int
	expired  bool
}

func (r *historyRepo) ListJobHistory(_ context.Context, _ historySide, _ primitive.ObjectID, before *primitive.ObjectID, limit int) ([]InstantJob, error) {
	r.gotLimit = limit
	start := 0
	if before != nil {
		start = len(r.jobs)
		for i, j := range r.jobs {
			if j.ID == *before {
				start = i + 1
			}
		}
	}
	end := start + limit
	if end > len(r.jobs) {
		end = len(r.jobs)
	}
	return r.jobs[start:end], nil
}

func (r *historyRepo) ListServices(context.Context, bool) ([]InstantService, error) {
	return []InstantService{{Code: "dishwashing", Name: "Dishwashing"}}, nil
}

func (r *historyRepo) ExpireStaleJobs(context.Context, primitive.ObjectID) error {
	r.expired = true
	return nil
}

func TestHistoryPaging(t *testing.T) {
	repo := &historyRepo{}
	for i := 0; i < 5; i++ {
		repo.jobs = append(repo.jobs, InstantJob{ID: primitive.NewObjectID(), Skill: "dishwashing", Status: JobStatusClosed})
	}
	svc := &InstantWorkServiceImpl{repo: repo}
	ctx := context.Background()
	user := primitive.NewObjectID()

	first, err := svc.RecruiterHistory(ctx, user, nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !repo.expired {
		t.Fatal("hirer history should expire stale bookings first")
	}
	if repo.gotLimit != 3 || len(first.Items) != 2 || first.NextBefore != repo.jobs[1].ID.Hex() || first.Items[0].ServiceName != "Dishwashing" {
		t.Fatalf("first page: limit %d, %+v", repo.gotLimit, first)
	}

	before, _ := primitive.ObjectIDFromHex(first.NextBefore)
	second, _ := svc.CandidateHistory(ctx, user, &before, 2)
	if len(second.Items) != 2 || second.Items[0].ID != repo.jobs[2].ID || second.NextBefore != repo.jobs[3].ID.Hex() {
		t.Fatalf("second page: %+v", second)
	}

	before, _ = primitive.ObjectIDFromHex(second.NextBefore)
	last, _ := svc.CandidateHistory(ctx, user, &before, 2)
	if len(last.Items) != 1 || last.NextBefore != "" {
		t.Fatalf("last page: %+v", last)
	}

	// No bookings: an empty list, never null
	empty, _ := (&InstantWorkServiceImpl{repo: &historyRepo{}}).CandidateHistory(ctx, user, nil, 0)
	if b, _ := json.Marshal(empty); string(b) != `{"items":[]}` {
		t.Fatalf("empty page: %s", b)
	}
}
