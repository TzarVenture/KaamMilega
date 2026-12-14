package instant_work

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// One booking by its id (gap G14), in any status, for the two people on it: the hirer who posted
// it and the worker who accepted it. The app uses it to show how a booking ended once the
// active-job endpoints return null.

// GetJob returns the booking to its hirer or its worker. Anyone else gets ErrJobNotFound, the same
// as for an id that doesn't exist, so the answer never says whose booking an id is.
func (s *InstantWorkServiceImpl) GetJob(ctx context.Context, userID, jobID primitive.ObjectID) (*InstantJob, error) {
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, ErrJobNotFound
	}
	isHirer := job.RecruiterID == userID
	isWorker := job.CandidateID != nil && *job.CandidateID == userID
	if !isHirer && !isWorker {
		return nil, ErrJobNotFound
	}
	// A booking nobody accepted in time is marked expired now, as the hirer's other reads do
	if job.Status == JobStatusDispatching && !job.ExpiresAt.After(time.Now()) {
		if err := s.expireStale(ctx, job.RecruiterID); err != nil {
			return nil, err
		}
		job.Status = JobStatusExpired
	}
	// Phone numbers only while the two need to reach each other
	if job.Status != JobStatusAccepted && job.Status != JobStatusInProgress {
		job.RecruiterMobile, job.CandidateMobile = "", ""
	}
	if isHirer {
		s.addHirerExtras(ctx, job)
		s.withGroup(ctx, job)
	} else {
		s.addWorkerTravel(ctx, job, false)
	}
	return job, nil
}

// addHirerExtras is what the hirer's views of a booking add to it, the same on the active job and
// on the by-id view: the worker's drive and position while on the way, the code for the current
// step, and the worker card.
func (s *InstantWorkServiceImpl) addHirerExtras(ctx context.Context, job *InstantJob) {
	s.addWorkerTravel(ctx, job, true)
	withCodes(job)
	withCancelTerms(job)
	s.addWorkerProfile(ctx, job)
	s.addPhotoCount(ctx, job)
}
