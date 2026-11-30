package application

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"km-backend/internal/features/job"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestTimelineStartsWithAppliedAndEndsAtStatus(t *testing.T) {
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	app := &Application{Status: "Rejected", CreatedAt: t0, UpdatedAt: t0.Add(48 * time.Hour),
		History: []StageEvent{{Status: "Shortlisted", At: t0.Add(time.Hour)}}}
	got := timeline(app)
	if len(got) != 3 || got[0].Status != "Applied" || got[1].Status != "Shortlisted" || got[2].Status != "Rejected" {
		t.Fatalf("timeline = %+v", got)
	}
}

func TestCandidateViewHidesEmployerReview(t *testing.T) {
	app := &Application{ID: primitive.NewObjectID(), Status: "Shortlisted", Rating: 2, Note: "rude on call"}
	for _, v := range []any{toMine(app, nil, nil), candidateOnly(app)} {
		b, _ := json.Marshal(v)
		if strings.Contains(string(b), "rude on call") || strings.Contains(string(b), `"rating"`) || strings.Contains(string(b), `"note"`) {
			t.Fatalf("private review leaked: %s", b)
		}
	}
}

func TestOnlyOpenJobsTakeApplications(t *testing.T) {
	for status, want := range map[string]bool{"Open": true, "": true, "Paused": false, "hold": false, "Closed": false, "expired": false, "filled": false, "Deleted": false} {
		if got := jobIsOpen(&job.Job{Status: status}); got != want {
			t.Errorf("jobIsOpen(%q) = %v, want %v", status, got, want)
		}
	}
	if jobIsOpen(&job.Job{Status: "Open", HiddenByAccount: true}) {
		t.Error("a hidden job must not take applications")
	}
}
