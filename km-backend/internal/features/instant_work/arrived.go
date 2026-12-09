package instant_work

import (
	"context"
	"fmt"

	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Arrival (G11): the worker taps "I've arrived" at the hirer's address. The booking stays ACCEPTED
// (billing starts only with the start code); the hirer is told and sees arrived_at.

// MarkArrived records the worker's arrival once. A second tap returns the booking unchanged and
// tells the hirer nothing new.
func (s *InstantWorkServiceImpl) MarkArrived(ctx context.Context, candidateID, jobID primitive.ObjectID) (*InstantJob, error) {
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job == nil || job.CandidateID == nil || *job.CandidateID != candidateID {
		return nil, ErrJobNotFound
	}
	if job.Status != JobStatusAccepted {
		return nil, ErrJobWrongState
	}
	if job.ArrivedAt != nil {
		return job, nil
	}
	arrived, err := s.repo.MarkJobArrived(ctx, jobID, candidateID)
	if err != nil {
		if err == ErrJobWrongState {
			// Lost a race: another tap got there first, or the booking moved on
			if now, gerr := s.repo.GetJobByID(ctx, jobID); gerr == nil && now != nil && now.Status == JobStatusAccepted && now.ArrivedAt != nil {
				return now, nil
			}
		}
		return nil, err
	}
	s.notify(notification.CreateNotificationRequest{
		UserID:   arrived.RecruiterID,
		ActorID:  &candidateID,
		Type:     "instant_job_arrived",
		Category: notification.CategoryJobs,
		Title:    "Worker has arrived",
		Message:  fmt.Sprintf("%s has arrived for your %s booking. Share the start code at the door.", firstName(arrived.CandidateName), s.skillLabel(ctx, arrived.Skill)),
		Link:     "/instant-milega",
		Metadata: map[string]interface{}{"job_id": jobID.Hex()},
	})
	return arrived, nil
}

// MarkJobArrived sets arrived_at on the worker's accepted job, only the first time
func (r *InstantWorkRepositoryImpl) MarkJobArrived(ctx context.Context, jobID, candidateID primitive.ObjectID) (*InstantJob, error) {
	return r.moveJob(ctx, `arrived_at = now()`, `id = ? AND candidate_id = ? AND status = ? AND arrived_at IS NULL`,
		ErrJobWrongState, jobID.Hex(), candidateID.Hex(), string(JobStatusAccepted))
}
