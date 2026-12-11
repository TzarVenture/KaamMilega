package instant_work

import (
	"context"
	"errors"
	"fmt"
	"time"

	"km-backend/internal/common/money"
	"km-backend/internal/features/notification"
	"km-backend/internal/features/wallet"
)

const (
	// cancelFeePaise is what the hirer pays the worker for cancelling after the free window
	cancelFeePaise int64 = 20_00
	// freeCancelWindow is how long after a worker accepts the hirer can still cancel for free
	freeCancelWindow = 2 * time.Minute
)

// withCancelTerms tells the hirer, while the worker is on the way, what cancelling costs and
// until when it is free
func withCancelTerms(job *InstantJob) {
	if job == nil || job.Status != JobStatusAccepted || job.MatchedAt == nil {
		return
	}
	freeUntil := job.MatchedAt.Add(freeCancelWindow)
	job.CancelFee, job.FreeCancelUntil = money.ToRupees(cancelFeePaise), &freeUntil
	if job.ArrivedAt == nil {
		job.NoShowAt = noShowFrom(job)
	}
}

// cancelAccepted is the hirer calling off a booking a worker has accepted but not started. Past
// the free window the worker gets the fee from the hirer's main balance; a hirer with less than
// that in the wallet still cancels, without the fee. The worker gets back the pass credit the
// booking took. All of it is one transaction with the status move, so a start racing the cancel
// can't leave half of it done.
func (s *InstantWorkServiceImpl) cancelAccepted(ctx context.Context, job *InstantJob) (*InstantJob, error) {
	now := time.Now()
	if isNoShow(job, now) {
		// The worker is late and hasn't arrived: free for the hirer, no credit back, a no-show
		cancelled, _, err := s.cancelAcceptedFor(ctx, job, 0, true)
		if err != nil {
			return nil, err
		}
		s.notifyNoShowCancel(ctx, cancelled)
		return cancelled, nil
	}
	fee, err := s.cancelFeeDue(ctx, job, now)
	if err != nil {
		return nil, err
	}
	cancelled, creditBack, err := s.cancelAcceptedFor(ctx, job, fee, false)
	if fee > 0 && errors.Is(err, wallet.ErrInsufficient) {
		// The hirer spent the money between the balance check and the charge: cancel without it
		cancelled, creditBack, err = s.cancelAcceptedFor(ctx, job, 0, false)
	}
	if err != nil {
		return nil, err
	}
	s.notifyCancelled(ctx, cancelled, creditBack)
	return cancelled, nil
}

// notifyNoShowCancel tells the worker the hirer cancelled because they didn't arrive in time
func (s *InstantWorkServiceImpl) notifyNoShowCancel(ctx context.Context, job *InstantJob) {
	if job.CandidateID == nil {
		return
	}
	s.notify(notification.CreateNotificationRequest{
		UserID:   *job.CandidateID,
		Type:     "instant_job_cancelled",
		Category: notification.CategoryJobs,
		Title:    "Booking cancelled",
		Message:  fmt.Sprintf("The hirer cancelled the %s kaam because you didn't arrive in time.", s.skillLabel(ctx, job.Skill)),
		Link:     "/instant-milega",
		Metadata: map[string]interface{}{"job_id": job.ID.Hex(), "reason": "no_show"},
	})
}

// cancelAcceptedFor cancels job charging fee (0 for none), and says whether the worker's credit
// went back. A no-show gets no credit back and is counted on the worker.
func (s *InstantWorkServiceImpl) cancelAcceptedFor(ctx context.Context, job *InstantJob, fee int64, noShow bool) (*InstantJob, bool, error) {
	var cancelled *InstantJob
	creditBack := false
	err := s.tx.Run(ctx, func(ctx context.Context) error {
		var err error
		if cancelled, err = s.repo.CancelAcceptedJob(ctx, job.ID, job.RecruiterID, fee); err != nil {
			return err
		}
		if fee > 0 {
			label := s.skillLabel(ctx, job.Skill)
			if err := s.payWorker(ctx, cancelled, workerPay{
				paise:     fee,
				refPrefix: "cancel",
				payDesc:   fmt.Sprintf("Cancellation fee: %s booking", label),
				earnDesc:  fmt.Sprintf("Cancellation fee for %s kaam", label),
				meta:      map[string]interface{}{"job_id": job.ID.Hex(), "skill": job.Skill, "reason": "cancel_fee"},
			}); err != nil {
				return err
			}
		}
		if noShow {
			return s.repo.CountWorkerMiss(ctx, *cancelled.CandidateID, "no_shows")
		}
		pass, err := s.repo.ReturnCredit(ctx, *cancelled.CandidateID, creditCost(cancelled.PaymentMethod))
		if err != nil || pass == nil {
			return err
		}
		creditBack = true
		return s.repo.SyncWorkerPass(ctx, *cancelled.CandidateID, pass.QuotaRemaining, pass.ExpiresAt)
	})
	return cancelled, creditBack, err
}

// cancelFeeDue is the fee for cancelling job at now: none inside the free window, none when the
// hirer's main balance can't cover it
func (s *InstantWorkServiceImpl) cancelFeeDue(ctx context.Context, job *InstantJob, now time.Time) (int64, error) {
	if job.MatchedAt == nil || now.Before(job.MatchedAt.Add(freeCancelWindow)) {
		return 0, nil
	}
	hirerWallet, err := s.walletService.GetWalletSummary(ctx, job.RecruiterID.Hex())
	if err != nil {
		return 0, err
	}
	if money.ToPaise(hirerWallet.MainBalance) < cancelFeePaise {
		return 0, nil
	}
	return cancelFeePaise, nil
}

// notifyCancelled tells the worker on the way that the booking is off, and what they got for it
func (s *InstantWorkServiceImpl) notifyCancelled(ctx context.Context, job *InstantJob, creditBack bool) {
	if job.CandidateID == nil {
		return
	}
	msg := fmt.Sprintf("The hirer cancelled the %s kaam.", s.skillLabel(ctx, job.Skill))
	if job.AmountPaise > 0 {
		msg += fmt.Sprintf(" %s is in your wallet earnings.", money.INR(job.AmountPaise))
	}
	if creditBack {
		msg += " Your pass credit is back."
	}
	s.notify(notification.CreateNotificationRequest{
		UserID:   *job.CandidateID,
		Type:     "instant_job_cancelled",
		Category: notification.CategoryJobs,
		Title:    "Booking cancelled",
		Message:  msg,
		Link:     "/instant-milega",
		Metadata: map[string]interface{}{"job_id": job.ID.Hex()},
	})
}
