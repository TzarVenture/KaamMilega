package instant_work

import (
	"context"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Book again (G9): the hirer repeats a past booking in one tap. The new booking copies the
// service, address, hours, notes, search radius and payment method (wallet or cash); the price comes from today's rate card. When
// a worker did the old booking, they are offered the new one first (if free and nearby); if they
// say no or let it run out, it goes to the other workers as usual.

// BookAgain makes a new booking from one of the hirer's past bookings
func (s *InstantWorkServiceImpl) BookAgain(ctx context.Context, recruiterID, oldJobID primitive.ObjectID) (*InstantJob, error) {
	old, err := s.repo.GetJobByID(ctx, oldJobID)
	if err != nil {
		return nil, err
	}
	if old == nil || old.RecruiterID != recruiterID {
		return nil, ErrJobNotFound
	}
	req := CreateInstantJobRequest{
		Skill:           old.Skill,
		Address:         old.Address,
		RadiusKm:        float64(old.SearchRadiusM) / 1000,
		DurationHours:   old.DurationHours,
		RequiredWorkers: 1,
		Notes:           old.Notes,
		PaymentMethod:   old.PaymentMethod,
	}
	if c := old.Location.Coordinates; len(c) == 2 {
		req.Lng, req.Lat = c[0], c[1]
	}
	preferred := preferredOf(old.CandidateID)
	if old.GroupID != nil {
		// A booking for several workers books as many again, asking each of the same workers first
		g, err := s.repo.GetGroup(ctx, *old.GroupID)
		if err != nil {
			return nil, err
		}
		jobs, err := s.repo.GroupJobs(ctx, *old.GroupID)
		if err != nil {
			return nil, err
		}
		if g != nil {
			req.Workers = g.WorkersWanted
			preferred = nil
			for _, j := range jobs {
				if j.CandidateID != nil && j.Status != JobStatusCancelled && j.Status != JobStatusExpired {
					preferred = append(preferred, *j.CandidateID)
				}
			}
		}
	}
	return s.createJob(ctx, recruiterID, req, preferred)
}

// preferredOf is the one worker to ask first, if any
func preferredOf(id *primitive.ObjectID) []primitive.ObjectID {
	if id == nil {
		return nil
	}
	return []primitive.ObjectID{*id}
}
