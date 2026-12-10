package instant_work

import (
	"context"
	"time"

	"km-backend/internal/features/user"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// The worker card the hirer sees once someone accepts their booking (gap G3: who is coming).

// WorkerProfile is that card. The name is already on the job as candidate_name.
type WorkerProfile struct {
	Avatar   string   `json:"avatar,omitempty"` // photo URL; none means show the first letter
	Rating   float64  `json:"rating"`           // average stars from Instant bookings, 0 before the first rating
	KaamDone int      `json:"kaam_done"`        // Instant bookings finished
	Badges   []string `json:"badges"`           // "verified", "top_rated", "police_checked", in display order
}

// workerCardTTL is how long a booking's worker card is reused
const workerCardTTL = 30 * time.Second

// cardKey is a booking and the worker on it (a booking can change worker when one cancels)
type cardKey struct{ job, worker primitive.ObjectID }

// addWorkerProfile puts the card on the hirer's job once a worker has accepted. The Instant record
// gives the rating and kaam done; the member record gives the current photo and the badges. When
// neither can be read the card is left out (the app shows the first letter), because an empty card
// would make an experienced worker look brand new.
func (s *InstantWorkServiceImpl) addWorkerProfile(ctx context.Context, job *InstantJob) {
	if job == nil || job.CandidateID == nil {
		return
	}
	// The hirer's app polls every few seconds; the card hardly changes, so it is built at most
	// every workerCardTTL per booking (a nil card is remembered too)
	now := time.Now()
	if card, ok := s.cards.get(cardKey{job.ID, *job.CandidateID}, now, workerCardTTL); ok {
		job.WorkerProfile = card
		return
	}
	defer func() { s.cards.put(cardKey{job.ID, *job.CandidateID}, job.WorkerProfile, now) }()
	profile := &WorkerProfile{Badges: []string{}}
	known := false
	if w, err := s.repo.GetWorkerByUserID(ctx, *job.CandidateID); err == nil && w != nil {
		profile.Avatar, profile.Rating, profile.KaamDone = w.Avatar, w.Rating, w.TotalGigs
		known = true
	}
	if u, err := s.userRepo.FindUserByID(ctx, job.CandidateID.Hex()); err == nil && u != nil {
		if u.ProfileImage != "" {
			profile.Avatar = u.ProfileImage
		}
		// Top rated means rated well for Instant Milega kaam, so it uses the Instant ratings, not
		// the general profile rating (no badge when they can't be read)
		card := *u
		card.RatingAverage, card.RatingCount = 0, 0
		if sum, err := s.repo.WorkerRatingSummary(ctx, *job.CandidateID); err == nil && sum != nil {
			card.RatingAverage, card.RatingCount = sum.Average, sum.Count
		}
		profile.Badges = user.BadgesOf(&card, time.Now())
		known = true
	}
	if known {
		job.WorkerProfile = profile
	}
}
