package instant_work

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"km-backend/internal/common/apperr"
	"km-backend/internal/common/money"
	"km-backend/internal/features/notification"
	"km-backend/internal/features/wallet"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// The gig flow: the hirer books a service from the rate card, the worker starts with the hirer's
// start code and finishes with the end code, the time between them is billed, and the money moves
// from the hirer's wallet to the worker's earnings. No KaamMilega fee at launch (client answer).

var (
	ErrServiceUnknown = apperr.New("INSTANT_SERVICE_UNKNOWN", "choose a service from the list")
	ErrWrongCode      = apperr.New("INSTANT_CODE_WRONG", "that code doesn't match. Ask the hirer for the code shown in their app")
	ErrNotStarted     = apperr.New("INSTANT_NOT_STARTED", "enter the start code before finishing")
	ErrAlreadyRated   = apperr.New("INSTANT_RATING_NOT_ALLOWED", "this booking can only be rated once, after it's finished")
	ErrRatingInvalid  = apperr.New("INSTANT_RATING_INVALID", "rate the worker from 1 to 5 stars")
)

// Billing: at least an hour, then in 15-minute steps (rounded up), at most 12 hours
const (
	minBilledMinutes  = 60
	billingStep       = 15
	maxBilledMinutes  = 12 * 60
	maxRatingComment  = 500
	workerAlertsLimit = 30
)

// billedMinutes is the time charged for a gig that ran from start to end
func billedMinutes(start, end time.Time) int {
	m := int(math.Ceil(end.Sub(start).Minutes()))
	if m < minBilledMinutes {
		return minBilledMinutes
	}
	if r := m % billingStep; r != 0 {
		m += billingStep - r
	}
	return min(m, maxBilledMinutes)
}

// gigAmountPaise is what a finished gig costs: the hourly rate for the billed time, or the flat
// pay of a job posted before the rate card
func gigAmountPaise(job *InstantJob, minutes int) int64 {
	rate := money.ToPaise(job.PayRate)
	if job.RateType == "flat" {
		return rate
	}
	return int64(math.Round(float64(rate) * float64(minutes) / 60))
}

func walletLow(needPaise int64) error {
	return apperr.New("INSTANT_WALLET_LOW",
		fmt.Sprintf("add money to your wallet first: one hour of this service is %s", money.INR(needPaise)))
}

// ListServices is the rate card the apps show
func (s *InstantWorkServiceImpl) ListServices(ctx context.Context) ([]InstantService, error) {
	return s.repo.ListServices(ctx, true)
}

// service finds an active service by its code (or its name, for older app versions)
func (s *InstantWorkServiceImpl) service(ctx context.Context, skill string) (*InstantService, error) {
	code := strings.ToLower(strings.TrimSpace(skill))
	if code == "" {
		return nil, ErrSkillRequired
	}
	svc, err := s.repo.GetService(ctx, code)
	if err != nil {
		return nil, err
	}
	if svc == nil {
		list, err := s.repo.ListServices(ctx, true)
		if err != nil {
			return nil, err
		}
		for i := range list {
			if strings.EqualFold(list[i].Name, strings.TrimSpace(skill)) {
				svc = &list[i]
				break
			}
		}
	}
	if svc == nil || !svc.Active {
		return nil, ErrServiceUnknown
	}
	return svc, nil
}

// priceJob applies the rate card to a new job and checks the hirer can pay for the first hour
func (s *InstantWorkServiceImpl) priceJob(ctx context.Context, recruiterID primitive.ObjectID, req CreateInstantJobRequest) (CreateInstantJobRequest, error) {
	svc, err := s.service(ctx, req.Skill)
	if err != nil {
		return req, err
	}
	req.Skill = svc.Code
	req.PayRate = svc.HourlyRate
	req.RateType = "hourly"
	if req.DurationHours == 0 {
		req.DurationHours = 1 // the hirer's estimate; billing uses the real time
	}
	// Cash is paid by hand at the end, so only wallet bookings need money for the first hour
	if s.walletService == nil || req.PaymentMethod == PaymentCash {
		return req, nil
	}
	sum, err := s.walletService.GetWalletSummary(ctx, recruiterID.Hex())
	if err != nil {
		return req, err
	}
	need := svc.RatePaise * minBilledMinutes / 60
	if n, _ := groupWorkers(req); n > 1 {
		need *= int64(n) // the first hour for every worker on the booking
		if money.ToPaise(sum.MainBalance) < need {
			return req, apperr.New("INSTANT_WALLET_LOW",
				fmt.Sprintf("add money to your wallet first: one hour for %d workers is %s", n, money.INR(need)))
		}
	}
	if money.ToPaise(sum.MainBalance) < need {
		return req, walletLow(need)
	}
	return req, nil
}

// StartGig is the worker entering the hirer's start code when they arrive
func (s *InstantWorkServiceImpl) StartGig(ctx context.Context, candidateID, jobID primitive.ObjectID, code string) (*InstantJob, error) {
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
	started, err := s.repo.StartJob(ctx, jobID, candidateID, strings.TrimSpace(code), newGigCode())
	if err != nil {
		return nil, err
	}
	if started == nil {
		return nil, ErrWrongCode
	}
	s.notify(notification.CreateNotificationRequest{
		UserID:   started.RecruiterID,
		ActorID:  &candidateID,
		Type:     "instant_job_started",
		Category: notification.CategoryJobs,
		Title:    "Booking started",
		Message:  fmt.Sprintf("%s has started your %s booking. Billing has begun.", started.CandidateName, s.skillLabel(ctx, started.Skill)),
		Link:     "/instant-milega",
		Metadata: map[string]interface{}{"job_id": jobID.Hex()},
	})
	return started, nil
}

// CompleteSpotJob is the worker entering the hirer's end code when the work is done. The gig is
// billed and paid from the hirer's wallet straight away.
func (s *InstantWorkServiceImpl) CompleteSpotJob(ctx context.Context, candidateID primitive.ObjectID, jobID primitive.ObjectID, code string) (*InstantJob, error) {
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job == nil || job.CandidateID == nil || *job.CandidateID != candidateID {
		return nil, ErrJobNotFound
	}
	switch job.Status {
	case JobStatusAccepted:
		return nil, ErrNotStarted
	case JobStatusInProgress:
	default:
		return nil, ErrJobWrongState
	}
	if job.EndCode == "" || strings.TrimSpace(code) != job.EndCode {
		return nil, ErrWrongCode
	}
	return s.endGig(ctx, job)
}

// FinishSpotJob is the hirer ending a started gig from their side (if the worker can't enter the
// code, or has left). It bills and pays exactly as the end code does.
func (s *InstantWorkServiceImpl) FinishSpotJob(ctx context.Context, recruiterID, jobID primitive.ObjectID) (*InstantJob, error) {
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, ErrJobNotFound
	}
	if job.RecruiterID != recruiterID {
		return nil, ErrUnauthorizedJob
	}
	if job.Status != JobStatusInProgress {
		return nil, ErrJobWrongState
	}
	return s.endGig(ctx, job)
}

// endGig records the end time and amount, then tries to pay. If the hirer's wallet is short the
// job stays finished with the amount due, and the hirer pays it from Close after topping up.
func (s *InstantWorkServiceImpl) endGig(ctx context.Context, job *InstantJob) (*InstantJob, error) {
	return s.endGigAt(ctx, job, time.Now())
}

// endGigAt is endGig with the end time given (the server ending a forgotten kaam bills up to its reminder)
func (s *InstantWorkServiceImpl) endGigAt(ctx context.Context, job *InstantJob, end time.Time) (*InstantJob, error) {
	if job.StartedAt == nil {
		return nil, ErrNotStarted
	}
	minutes := billedMinutes(*job.StartedAt, end)
	ended, err := s.repo.EndJob(ctx, job.ID, end, minutes, gigAmountPaise(job, minutes))
	if err != nil {
		return nil, err
	}
	paid, err := s.settle(ctx, ended)
	switch {
	case err == nil:
		ended = paid
		s.notifyGigPaid(ctx, ended)
	case errors.Is(err, wallet.ErrInsufficient):
		s.notify(notification.CreateNotificationRequest{
			UserID:   ended.RecruiterID,
			Type:     "instant_job_payment_due",
			Category: notification.CategoryJobs,
			Title:    "Payment due for your booking",
			Message:  fmt.Sprintf("Your %s booking is finished. Add %s to your wallet and pay the worker.", s.skillLabel(ctx, ended.Skill), money.INR(ended.AmountPaise)),
			Link:     "/instant-milega",
			Metadata: map[string]interface{}{"job_id": ended.ID.Hex()},
		})
	default:
		log.Printf("instant work: paying gig %s: %v", ended.ID.Hex(), err)
	}
	return ended, nil
}

// workerPay is one payment from a booking's hirer to its worker. refPrefix goes before "pay" and
// "earn" in the ledger references ("" for the booking itself), so each payment on a job is fixed
// and can't be made twice.
type workerPay struct {
	paise             int64
	refPrefix         string
	payDesc, earnDesc string
	meta              map[string]interface{}
}

// payWorker moves p from the hirer's main balance to the worker's earnings. Run it in a
// transaction. Main balance only: bonus credit (cashback, coupons, referral rewards) pays
// KaamMilega, never another member, or it would become withdrawable cash.
func (s *InstantWorkServiceImpl) payWorker(ctx context.Context, job *InstantJob, p workerPay) error {
	ref := "gig:" + job.ID.Hex() + ":" + p.refPrefix
	if _, _, err := s.walletService.RecordTransaction(ctx, wallet.RecordTransactionInput{
		UserID:        job.RecruiterID,
		Type:          wallet.TypeDebit,
		TargetBalance: wallet.BalanceMain,
		Category:      wallet.CategoryGigPayment,
		Amount:        money.ToRupees(p.paise),
		ReferenceID:   ref + "pay",
		Description:   p.payDesc,
		Metadata:      p.meta,
	}); err != nil {
		return err
	}
	_, _, err := s.walletService.RecordTransaction(ctx, wallet.RecordTransactionInput{
		UserID:        *job.CandidateID,
		Type:          wallet.TypeCredit,
		TargetBalance: wallet.BalanceEarnings,
		Category:      wallet.CategoryGigPayout,
		Amount:        money.ToRupees(p.paise),
		ReferenceID:   ref + "earn",
		Description:   p.earnDesc,
		Metadata:      p.meta,
	})
	return err
}

// settle pays a finished gig: the hirer's main wallet balance to the worker's earnings,
// all in one transaction with closing the job. Paying twice is impossible: only one close wins,
// and the ledger references are fixed per job.
func (s *InstantWorkServiceImpl) settle(ctx context.Context, job *InstantJob) (*InstantJob, error) {
	var closed *InstantJob
	err := s.tx.Run(ctx, func(ctx context.Context) error {
		var err error
		if closed, err = s.repo.MarkJobPaid(ctx, job.ID); err != nil {
			return err
		}
		// A cash booking is paid by hand: closing it is all there is to do
		if job.AmountPaise > 0 && job.CandidateID != nil && job.PaymentMethod != PaymentCash {
			label := s.skillLabel(ctx, job.Skill)
			if err := s.payWorker(ctx, job, workerPay{
				paise:    job.AmountPaise,
				payDesc:  fmt.Sprintf("Instant Milega booking: %s", label),
				earnDesc: fmt.Sprintf("Earnings from %s kaam", label),
				meta:     map[string]interface{}{"job_id": job.ID.Hex(), "skill": job.Skill, "billed_minutes": job.BilledMinutes},
			}); err != nil {
				return err
			}
		}
		if job.CandidateID != nil {
			return s.repo.IncrementWorkerGigs(ctx, *job.CandidateID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.emailBills(closed) // in the background, after the payment is saved (bill_email.go)
	return closed, nil
}

func (s *InstantWorkServiceImpl) notifyGigPaid(ctx context.Context, job *InstantJob) {
	if job.CandidateID == nil {
		return
	}
	if job.PaymentMethod == PaymentCash {
		label := s.skillLabel(ctx, job.Skill)
		s.notify(notification.CreateNotificationRequest{
			UserID: *job.CandidateID, Type: "instant_job_cash_due", Category: notification.CategoryJobs,
			Title:    "Collect cash",
			Message:  fmt.Sprintf("Collect %s in cash from the customer for your %s kaam.", money.INR(job.AmountPaise), label),
			Link:     "/instant-milega",
			Metadata: map[string]interface{}{"job_id": job.ID.Hex()},
		})
		s.notify(notification.CreateNotificationRequest{
			UserID: job.RecruiterID, Type: "instant_job_cash_due", Category: notification.CategoryJobs,
			Title:    "Pay in cash",
			Message:  fmt.Sprintf("Your %s booking is done. Pay %s in cash to %s.", label, money.INR(job.AmountPaise), firstName(job.CandidateName)),
			Link:     "/instant-milega",
			Metadata: map[string]interface{}{"job_id": job.ID.Hex()},
		})
		return
	}
	s.notify(notification.CreateNotificationRequest{
		UserID:   *job.CandidateID,
		Type:     "instant_job_paid",
		Category: notification.CategoryJobs,
		Title:    "You've been paid",
		Message:  fmt.Sprintf("%s for your %s kaam is in your wallet earnings.", money.INR(job.AmountPaise), s.skillLabel(ctx, job.Skill)),
		Link:     "/wallet",
		Metadata: map[string]interface{}{"job_id": job.ID.Hex()},
	})
}

// CloseSpotJob is the hirer settling a finished gig. A billed gig is paid from the wallet here if
// it wasn't paid when it ended; a job from before billing is just closed.
func (s *InstantWorkServiceImpl) CloseSpotJob(ctx context.Context, recruiterID primitive.ObjectID, jobID primitive.ObjectID) (*InstantJob, error) {
	if err := s.requireJob(ctx, jobID, func(j *InstantJob) bool { return j.RecruiterID == recruiterID }); err != nil {
		return nil, err
	}
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job.Status != JobStatusCompleted {
		return nil, ErrJobNotCompleted
	}
	closed, err := s.settle(ctx, job)
	if err != nil {
		if errors.Is(err, ErrJobWrongState) {
			return nil, ErrJobNotCompleted
		}
		return nil, err
	}
	if closed.AmountPaise > 0 {
		s.notifyGigPaid(ctx, closed)
	}
	return closed, nil
}

// RateGig is the hirer rating the worker after the gig, once
func (s *InstantWorkServiceImpl) RateGig(ctx context.Context, recruiterID, jobID primitive.ObjectID, rating int, comment string) (*InstantJob, error) {
	if rating < 1 || rating > 5 {
		return nil, ErrRatingInvalid
	}
	comment = strings.TrimSpace(comment)
	if utf8.RuneCountInString(comment) > maxRatingComment {
		return nil, invalid(fmt.Sprintf("the comment can be up to %d characters", maxRatingComment))
	}
	if err := s.requireJob(ctx, jobID, func(j *InstantJob) bool { return j.RecruiterID == recruiterID }); err != nil {
		return nil, err
	}
	var rated *InstantJob
	err := s.tx.Run(ctx, func(ctx context.Context) error {
		var err error
		if rated, err = s.repo.RateJob(ctx, jobID, recruiterID, rating, comment); err != nil {
			return err
		}
		return s.repo.RefreshWorkerRating(ctx, *rated.CandidateID)
	})
	if err != nil {
		return nil, err
	}
	return rated, nil
}

// withCodes adds the codes the hirer reads out: the start code until the gig starts, then the
// end code until it ends
func withCodes(job *InstantJob) {
	if job == nil {
		return
	}
	switch job.Status {
	case JobStatusAccepted:
		if job.StartCode != "" {
			job.Codes = &JobCodes{StartCode: job.StartCode}
		}
	case JobStatusInProgress:
		if job.EndCode != "" {
			job.Codes = &JobCodes{EndCode: job.EndCode}
		}
	}
}

// alertNearbyWorkers tells every free worker near a booking about it, once it opens to everyone
// (after the one-at-a-time offers). Workers who declined it are left out. It runs in the
// background, so a slow notification never holds anything up.
func (s *InstantWorkServiceImpl) alertNearbyWorkers(job *InstantJob) {
	if s.notifService == nil || len(job.Location.Coordinates) != 2 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		workers, err := s.repo.FindNearbyWorkers(ctx, job.Location.Coordinates[0], job.Location.Coordinates[1],
			float64(radiusMetres(job.SearchRadiusM)), job.Skill, workerAlertsLimit)
		if err != nil {
			log.Printf("instant work: workers to alert for %s: %v", job.ID.Hex(), err)
			return
		}
		declined, err := s.repo.DeclinedWorkers(ctx, job.ID)
		if err != nil {
			log.Printf("instant work: workers who declined %s: %v", job.ID.Hex(), err)
		}
		label := s.skillLabel(ctx, job.Skill)
		for _, w := range workers {
			if w.UserID == job.RecruiterID || declined[w.UserID] {
				continue
			}
			_, _ = s.notifService.CreateNotification(ctx, notification.CreateNotificationRequest{
				UserID:   w.UserID,
				Type:     "instant_job_nearby",
				Category: notification.CategoryJobs,
				Title:    "New kaam near you",
				Message:  fmt.Sprintf("%s, %.1f km away, %s an hour. Accept it before someone else does.", label, w.DistanceMeters/1000, money.INR(money.ToPaise(job.PayRate))),
				Link:     "/instant-milega",
				Metadata: map[string]interface{}{"job_id": job.ID.Hex(), "skill": job.Skill},
			})
		}
	}()
}

// skillLabel is a service's name for messages, or the code itself if it isn't on the rate card
func (s *InstantWorkServiceImpl) skillLabel(ctx context.Context, code string) string {
	if svc, err := s.repo.GetService(ctx, code); err == nil && svc != nil {
		return svc.Name
	}
	return code
}
