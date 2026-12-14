package instant_work

import (
	"context"
	"fmt"
	"log"
	"time"

	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Worker cancel and no-show.
//
// A worker who accepted a booking can cancel it until the start code. The booking goes straight
// back into the search (a fresh bookingWindow) without them, the hirer is told, and the worker's
// pass credit is not given back; the cancel is counted on the worker.
//
// A worker who hasn't tapped "I've arrived" noShowAfter after accepting (after the start time for a
// booking for later) is late: from then the hirer's cancel is free and the worker gets no credit
// back. At noShowCancelAfter the booking is cancelled on its own and counted as a no-show.
const (
	noShowAfter       = 45 * time.Minute
	noShowCancelAfter = 90 * time.Minute
)

// noShowFrom is when a worker who hasn't arrived counts as late
func noShowFrom(job *InstantJob) *time.Time {
	if job.MatchedAt == nil {
		return nil
	}
	from := *job.MatchedAt
	if job.ScheduledAt != nil && job.ScheduledAt.After(from) {
		from = *job.ScheduledAt
	}
	at := from.Add(noShowAfter)
	return &at
}

// isNoShow says whether the worker on job is late at now
func isNoShow(job *InstantJob, now time.Time) bool {
	at := noShowFrom(job)
	return job.Status == JobStatusAccepted && job.ArrivedAt == nil && at != nil && !now.Before(*at)
}

// WithdrawJob is the worker cancelling a booking they accepted, before the start code
func (s *InstantWorkServiceImpl) WithdrawJob(ctx context.Context, candidateID, jobID primitive.ObjectID) (*InstantJob, error) {
	if err := s.requireJob(ctx, jobID, func(j *InstantJob) bool { return j.CandidateID != nil && *j.CandidateID == candidateID }); err != nil {
		return nil, err
	}
	var back *InstantJob
	err := s.tx.Run(ctx, func(ctx context.Context) error {
		var err error
		if back, err = s.repo.ReturnJobToSearch(ctx, jobID, candidateID); err != nil {
			return err
		}
		if err := s.repo.MarkWorkerCancelled(ctx, jobID, candidateID); err != nil {
			return err
		}
		// A booking for several workers searches again for this place, so its end push can go out again
		if back.GroupID != nil {
			if err := s.repo.ReopenGroupSearch(ctx, *back.GroupID); err != nil {
				return err
			}
		}
		return s.repo.CountWorkerMiss(ctx, candidateID, "cancels")
	})
	if err != nil {
		return nil, err
	}
	if err := s.offerNext(ctx, jobID); err != nil {
		log.Printf("instant work: offering %s after a worker cancel: %v", jobID.Hex(), err)
	}
	s.notify(notification.CreateNotificationRequest{
		UserID:   back.RecruiterID,
		ActorID:  &candidateID,
		Type:     "instant_job_worker_cancelled",
		Category: notification.CategoryJobs,
		Title:    "Finding you another worker",
		Message:  fmt.Sprintf("The worker can't come for your %s booking. We're finding you another worker.", s.skillLabel(ctx, back.Skill)),
		Link:     "/instant-milega?mode=hire",
		Metadata: map[string]interface{}{"job_id": jobID.Hex()},
	})
	return back, nil
}

// cancelNoShows cancels the accepted bookings whose worker never arrived, and tells both sides
func (s *InstantWorkServiceImpl) cancelNoShows(ctx context.Context) error {
	jobs, err := s.repo.CancelNoShowJobs(ctx, noShowCancelAfter, offerSweepBatch)
	if err != nil {
		return err
	}
	for i := range jobs {
		job := &jobs[i]
		label := s.skillLabel(ctx, job.Skill)
		if job.CandidateID != nil {
			if err := s.repo.CountWorkerMiss(ctx, *job.CandidateID, "no_shows"); err != nil {
				log.Printf("instant work: counting no-show on %s: %v", job.ID.Hex(), err)
			}
			s.notify(notification.CreateNotificationRequest{
				UserID:   *job.CandidateID,
				Type:     "instant_job_cancelled",
				Category: notification.CategoryJobs,
				Title:    "Booking cancelled",
				Message:  fmt.Sprintf("The %s kaam was cancelled because you didn't arrive in time.", label),
				Link:     "/instant-milega",
				Metadata: map[string]interface{}{"job_id": job.ID.Hex(), "reason": "no_show"},
			})
		}
		s.notify(notification.CreateNotificationRequest{
			UserID:   job.RecruiterID,
			Type:     "instant_job_no_show",
			Category: notification.CategoryJobs,
			Title:    "Worker didn't come",
			Message:  fmt.Sprintf("The worker didn't arrive for your %s booking, so we cancelled it. You pay nothing. Book again to find another worker.", label),
			Link:     "/instant-milega?mode=hire",
			Metadata: map[string]interface{}{"job_id": job.ID.Hex()},
		})
	}
	return nil
}

// ---------------------------------------------------------------------------------------------
// Repository
// ---------------------------------------------------------------------------------------------

// ReturnJobToSearch takes the worker off a booking they accepted but haven't started, and starts a
// fresh search for it. Only one of this and a start or hirer cancel can win.
func (r *InstantWorkRepositoryImpl) ReturnJobToSearch(ctx context.Context, jobID, candidateID primitive.ObjectID) (*InstantJob, error) {
	return r.moveJob(ctx, `status = ?, candidate_id = NULL, candidate_name = NULL, candidate_mobile = NULL,
		matched_at = NULL, start_code = NULL, arrived_at = NULL, arrival_lat = NULL, arrival_lng = NULL, arrival_accuracy_m = NULL, arrival_distance_m = NULL, location_verified = false,
		offer_mode = ?, offered_to = NULL, offer_expires_at = NULL,
		expires_at = greatest(coalesce(scheduled_at, now()), now() + ?::interval), updated_at = now()`,
		`id = ? AND candidate_id = ? AND status = ?`, ErrJobWrongState,
		string(JobStatusDispatching), offerModeQueue, interval(bookingWindow),
		jobID.Hex(), candidateID.Hex(), string(JobStatusAccepted))
}

// MarkWorkerCancelled records that the worker cancelled this booking, so it is never offered to
// them again and they can't take it from the open feed
func (r *InstantWorkRepositoryImpl) MarkWorkerCancelled(ctx context.Context, jobID, workerID primitive.ObjectID) error {
	return r.conn(ctx).Exec(`INSERT INTO instant_job_offers (job_id, worker_id, expires_at, outcome, decided_at)
		VALUES (?, ?, now(), 'worker_cancelled', now())
		ON CONFLICT (job_id, worker_id) DO UPDATE SET outcome = 'worker_cancelled', decided_at = now()`,
		jobID.Hex(), workerID.Hex()).Error
}

// CountWorkerMiss adds one to the worker's cancels or no_shows
func (r *InstantWorkRepositoryImpl) CountWorkerMiss(ctx context.Context, userID primitive.ObjectID, column string) error {
	if column != "cancels" && column != "no_shows" {
		return fmt.Errorf("unknown worker count %q", column)
	}
	return r.conn(ctx).Exec(`INSERT INTO instant_workers (id, user_id, `+column+`) VALUES (?, ?, 1)
		ON CONFLICT (user_id) DO UPDATE SET `+column+` = instant_workers.`+column+` + 1`,
		primitive.NewObjectID().Hex(), userID.Hex()).Error
}

// CancelNoShowJobs cancels accepted bookings whose worker hasn't arrived cancelAfter past the time
// they were due to start coming (accepted, or the start time of a booking for later). No fee.
func (r *InstantWorkRepositoryImpl) CancelNoShowJobs(ctx context.Context, cancelAfter time.Duration, limit int) ([]InstantJob, error) {
	return r.jobsQuery(ctx, `UPDATE instant_jobs SET status = ?, cancelled_at = now(), updated_at = now()
		WHERE id IN (SELECT id FROM instant_jobs WHERE status = ? AND arrived_at IS NULL
			AND greatest(matched_at, coalesce(scheduled_at, matched_at)) <= now() - ?::interval
			ORDER BY matched_at LIMIT ? FOR UPDATE SKIP LOCKED)
		RETURNING `+jobColumns, string(JobStatusCancelled), string(JobStatusAccepted), interval(cancelAfter), limit)
}
