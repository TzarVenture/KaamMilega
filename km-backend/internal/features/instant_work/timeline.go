package instant_work

import (
	"context"
	"sort"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Proof of work (C04): a booking's timeline, built from the booking's own times plus its arrival
// and photo rows. A booking for several workers (G10) has one timeline merging every worker's.

// Timeline event types, in the order they are shown when two happen at the same moment
var timelineOrder = map[string]int{
	"booked": 0, "accepted": 1, "arrived": 2, "photos_added": 3, "started": 4, "finished": 5, "paid": 6, "cancelled": 7,
}

const timelineThumbnails = 3

// TimelineEvent is one step of a booking. The app words it for the hirer ("booking") or the worker
// ("kaam").
type TimelineEvent struct {
	Type             string             `json:"type"` // booked, accepted, arrived, photos_added, started, finished, paid, cancelled
	At               time.Time          `json:"at"`
	JobID            *primitive.ObjectID `json:"job_id,omitempty"` // empty on a group's single "booked"
	WorkerName       string             `json:"worker_name,omitempty"`
	LocationVerified *bool              `json:"location_verified,omitempty"` // arrived
	DistanceM        *float64           `json:"distance_m,omitempty"`        // arrived with GPS
	PhotoCount       int                `json:"photo_count,omitempty"`       // photos_added
	Thumbnails       []string           `json:"thumbnails,omitempty"`        // photos_added: up to 3 short-lived links
	Amount           float64            `json:"amount,omitempty"`            // paid, rupees
}

// JobTimeline is the booking's timeline for its hirer or its worker (whose photo entries are their
// own photos). Anyone else gets ErrJobNotFound.
func (s *InstantWorkServiceImpl) JobTimeline(ctx context.Context, userID, jobID primitive.ObjectID) ([]TimelineEvent, error) {
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, ErrJobNotFound
	}
	var only *primitive.ObjectID
	switch {
	case job.RecruiterID == userID:
	case job.CandidateID != nil && *job.CandidateID == userID:
		only = &userID
	default:
		return nil, ErrJobNotFound
	}
	events, err := s.jobEvents(ctx, job, only, true)
	if err != nil {
		return nil, err
	}
	sortTimeline(events)
	return events, nil
}

// GroupTimeline is the timeline of a booking for several workers, every worker's steps merged, for
// its hirer only
func (s *InstantWorkServiceImpl) GroupTimeline(ctx context.Context, recruiterID, groupID primitive.ObjectID) ([]TimelineEvent, error) {
	// The group's rows only: the hirer's extras (worker travel, maps) aren't needed here
	g, err := s.repo.GetGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if g == nil || g.RecruiterID != recruiterID {
		return nil, ErrGroupNotFound
	}
	jobs, err := s.repo.GroupJobs(ctx, groupID)
	if err != nil {
		return nil, err
	}
	events := []TimelineEvent{{Type: "booked", At: g.CreatedAt}}
	for i := range jobs {
		job := &jobs[i]
		if job.CreatedAt.Before(events[0].At) {
			events[0].At = job.CreatedAt
		}
		more, err := s.jobEvents(ctx, job, nil, false)
		if err != nil {
			return nil, err
		}
		events = append(events, more...)
	}
	sortTimeline(events)
	return events, nil
}

// jobEvents is one booking's steps. Photo entries are only of workerID's photos when it is set.
func (s *InstantWorkServiceImpl) jobEvents(ctx context.Context, job *InstantJob, workerID *primitive.ObjectID, withBooked bool) ([]TimelineEvent, error) {
	var events []TimelineEvent
	add := func(kind string, at *time.Time) *TimelineEvent {
		if at == nil || at.IsZero() {
			return nil
		}
		events = append(events, TimelineEvent{Type: kind, At: *at, JobID: &job.ID, WorkerName: job.CandidateName})
		return &events[len(events)-1]
	}
	if withBooked {
		created := job.CreatedAt
		if ev := add("booked", &created); ev != nil {
			ev.WorkerName = ""
		}
	}
	add("accepted", job.MatchedAt)
	if job.Arrival != nil {
		ev := add("arrived", &job.Arrival.At)
		verified := job.Arrival.Verified
		ev.LocationVerified, ev.DistanceM = &verified, job.Arrival.DistanceM
	}
	add("started", job.StartedAt)
	add("finished", job.EndedAt)
	if ev := add("paid", job.PaidAt); ev != nil {
		ev.Amount = job.Amount
	}
	if job.Status == JobStatusCancelled {
		at := job.CancelledAt
		if at == nil {
			at = &job.UpdatedAt
		}
		add("cancelled", at)
	}

	photos, err := s.repo.ListJobPhotos(ctx, job.ID, workerID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for i := 0; i < len(photos); {
		// Photos by the same worker within a minute of the first are one entry, as in the push
		first := photos[i]
		ev := TimelineEvent{Type: "photos_added", At: first.UploadedAt, JobID: &job.ID, WorkerName: job.CandidateName}
		if job.CandidateID == nil || *job.CandidateID != first.WorkerID {
			ev.WorkerName = ""
		}
		j := i
		for ; j < len(photos) && photos[j].WorkerID == first.WorkerID && photos[j].UploadedAt.Sub(first.UploadedAt) <= photoPushGroup; j++ {
			ev.PhotoCount++
			if len(ev.Thumbnails) < timelineThumbnails {
				if url, _ := s.photoLink(ctx, photos[j].storageKey, now); url != "" {
					ev.Thumbnails = append(ev.Thumbnails, url)
				}
			}
		}
		events = append(events, ev)
		i = j
	}
	return events, nil
}

func sortTimeline(events []TimelineEvent) {
	sort.SliceStable(events, func(i, j int) bool {
		// The booking comes first even if the server clock that stamped it ran a little behind the database's
		if bi, bj := events[i].Type == "booked", events[j].Type == "booked"; bi != bj {
			return bi
		}
		if !events[i].At.Equal(events[j].At) {
			return events[i].At.Before(events[j].At)
		}
		return timelineOrder[events[i].Type] < timelineOrder[events[j].Type]
	})
}
