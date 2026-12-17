package instant_work

import (
	"context"
	"fmt"
	"log"
	"time"

	"km-backend/internal/common/apperr"
	"km-backend/internal/common/money"
	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.uber.org/fx"
)

// One-at-a-time offers, the way Urban Company and Snabbit hand out work: a new booking goes to
// the best free worker nearby, who has offerWindow to accept or decline. Then it goes to the next
// worker. After maxQueuedOffers workers, or when nobody else is free, it opens to every free
// worker nearby (the alert-everyone behaviour from before). The booking ends unaccepted at
// bookingWindow.
//
// All the state is in instant_jobs and instant_job_offers, and a background worker moves offers
// on every offerSweepEvery, so a restart or deploy never loses an offer.
const (
	offerWindow     = 60 * time.Second
	maxQueuedOffers = 3
	bookingWindow   = 8 * time.Minute
	offerSweepEvery = 5 * time.Second
	offerSweepBatch = 50
)

// ErrOfferGone: the worker no longer holds this offer (it ran out, was taken or cancelled)
var ErrOfferGone = apperr.New("INSTANT_OFFER_GONE", "this kaam is no longer offered to you")

// offerNext moves one booking on: it closes an offer that ran out, then offers the booking to the
// next worker, or opens it to everyone. A live offer is left alone, and so is a booking another
// server is handling at this moment.
func (s *InstantWorkServiceImpl) offerNext(ctx context.Context, jobID primitive.ObjectID) error {
	var offered, opened *InstantJob
	var worker *NearbyCandidateResult
	err := s.tx.Run(ctx, func(ctx context.Context) error {
		job, err := s.repo.LockQueuedJob(ctx, jobID)
		if err != nil || job == nil {
			return err
		}
		// A booking for several workers offers its places one at a time, so two can't ask one worker
		if job.GroupID != nil {
			if err := s.repo.LockGroup(ctx, *job.GroupID); err != nil {
				return err
			}
		}
		now := time.Now()
		if job.OfferedTo != nil {
			if job.OfferExpiresAt != nil && job.OfferExpiresAt.After(now) {
				return nil
			}
			if err := s.repo.CloseOffer(ctx, job.ID, *job.OfferedTo, "expired"); err != nil {
				return err
			}
			if err := s.repo.ClearOffer(ctx, job.ID); err != nil {
				return err
			}
		}
		if job.OffersMade < maxQueuedOffers {
			// A worker whose KYC lapsed while online (expired, rejected, or the service now needs
			// more) is taken offline and skipped, so the booking doesn't wait on an offer they can't take
			for tries := 0; tries < maxOfferSkips; tries++ {
				if worker, err = s.repo.NextOfferWorker(ctx, job); err != nil || worker == nil {
					break
				}
				ok, err := s.workerQualifies(ctx, worker.UserID, job.Skill)
				if err != nil {
					return err
				}
				if ok {
					break
				}
				if err := s.repo.SetWorkerFreeNow(ctx, worker.UserID, false); err != nil {
					return err
				}
				worker = nil
			}
			if err != nil {
				return err
			}
			if worker != nil {
				offered, err = s.repo.MakeOffer(ctx, job.ID, worker.UserID, now.Add(offerWindow))
				return err
			}
		}
		opened, err = s.repo.OpenJob(ctx, job.ID)
		return err
	})
	if err != nil {
		return err
	}
	switch {
	case offered != nil:
		s.sendOffer(ctx, offered, worker)
	case opened != nil:
		s.alertNearbyWorkers(opened)
	}
	return nil
}

// offerKey picks the offer's words: a past customer asking for this worker again says so
func offerKey(job *InstantJob, worker *NearbyCandidateResult) string {
	if job.PreferredWorkerID != nil && *job.PreferredWorkerID == worker.UserID {
		return "offer_again"
	}
	return "offer"
}

// sendOffer tells the worker the booking is theirs to take for the next 60 seconds
func (s *InstantWorkServiceImpl) sendOffer(ctx context.Context, job *InstantJob, worker *NearbyCandidateResult) {
	deadline := ""
	if job.OfferExpiresAt != nil {
		deadline = job.OfferExpiresAt.UTC().Format(time.RFC3339)
	}
	args := map[string]string{
		"skill": s.skillLabel(ctx, job.Skill), "km": fmt.Sprintf("%.1f", worker.DistanceKm), "rate": money.INR(money.ToPaise(job.PayRate)),
	}
	s.notifyText(offerKey(job, worker), args, notification.CreateNotificationRequest{
		UserID:   worker.UserID,
		Link:     "/instant-milega",
		Metadata: map[string]interface{}{"job_id": job.ID.Hex(), "skill": job.Skill, "offer_expires_at": deadline},
	})
}

// AdvanceOffers moves on every booking whose offer ran out, or that has no offer yet. The
// background worker calls it every few seconds; it returns how many bookings it looked at.
func (s *InstantWorkServiceImpl) AdvanceOffers(ctx context.Context) (int, error) {
	if err := s.startScheduled(ctx); err != nil {
		log.Printf("instant work: starting scheduled bookings: %v", err)
	}
	if err := s.expireSearches(ctx); err != nil {
		log.Printf("instant work: expiring bookings nobody accepted: %v", err)
	}
	if err := s.remindLongKaam(ctx); err != nil {
		log.Printf("instant work: reminding long kaam: %v", err)
	}
	if err := s.autoEndKaam(ctx); err != nil {
		log.Printf("instant work: auto-ending kaam: %v", err)
	}
	if err := s.cancelNoShows(ctx); err != nil {
		log.Printf("instant work: cancelling no-shows: %v", err)
	}
	ids, err := s.repo.DueQueuedJobs(ctx, offerSweepBatch)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := s.offerNext(ctx, id); err != nil {
			log.Printf("instant work: moving offer on for %s: %v", id.Hex(), err)
		}
	}
	return len(ids), nil
}

// DeclineOffer is the worker turning down the booking offered to them. It goes to the next
// worker straight away.
func (s *InstantWorkServiceImpl) DeclineOffer(ctx context.Context, workerID, jobID primitive.ObjectID) error {
	var declined *InstantJob
	err := s.tx.Run(ctx, func(ctx context.Context) error {
		var err error
		declined, err = s.repo.DeclineOffer(ctx, jobID, workerID)
		return err
	})
	if err != nil {
		return err
	}
	if declined == nil {
		return ErrOfferGone
	}
	if err := s.offerNext(ctx, jobID); err != nil {
		// The background worker picks it up within seconds
		log.Printf("instant work: offering %s after a decline: %v", jobID.Hex(), err)
	}
	return nil
}

// liveOfferFor is the booking offered to this worker right now, without the hirer's number
func (s *InstantWorkServiceImpl) liveOfferFor(ctx context.Context, workerID primitive.ObjectID) (*InstantJob, error) {
	job, err := s.repo.LiveOfferForWorker(ctx, workerID)
	if err != nil || job == nil {
		return nil, err
	}
	job.RecruiterMobile = "" // shared only once the worker accepts
	return job, nil
}

// RegisterOfferWorker runs AdvanceOffers in the background every few seconds
func RegisterOfferWorker(lc fx.Lifecycle, svc InstantWorkService) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			go func() {
				defer close(done)
				ticker := time.NewTicker(offerSweepEvery)
				var lastPhotoSweep time.Time
				defer ticker.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
						runCtx, stop := context.WithTimeout(ctx, 30*time.Second)
						if _, err := svc.AdvanceOffers(runCtx); err != nil {
							log.Printf("instant work: offer worker: %v", err)
						}
						// Photo pushes go out once a minute's uploads are in (photos.go)
						if _, err := svc.SendPhotoPushes(runCtx); err != nil {
							log.Printf("instant work: photo pushes: %v", err)
						}
						// Photos older than 90 days are deleted, a small batch at a time
						if time.Since(lastPhotoSweep) >= photoSweepEvery {
							lastPhotoSweep = time.Now()
							if _, err := svc.SweepOldPhotos(runCtx); err != nil {
								log.Printf("instant work: old photo sweep: %v", err)
							}
						}
						stop()
					}
				}
			}()
			return nil
		},
		OnStop: func(stopCtx context.Context) error {
			cancel()
			select {
			case <-done:
			case <-stopCtx.Done():
			}
			return nil
		},
	})
}
