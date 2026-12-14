package instant_work

import (
	"context"
	"fmt"

	"km-backend/internal/common/apperr"
	"km-backend/internal/common/money"
	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Cash confirmation: a cash booking is paid by hand, so after the kaam ends the worker says
// whether they got the money. "Not paid" tells the hirer and leaves cash_status = not_paid for
// support to follow up. A worker can change "not paid" to "received" (the hirer paid later), never
// the other way.
const (
	CashReceived = "received"
	CashNotPaid  = "not_paid"
)

var ErrCashConfirm = apperr.New("INSTANT_CASH_CONFIRM_NOT_ALLOWED", "only a finished cash kaam can be confirmed, and a received payment can't be changed")

// ConfirmCash is the worker saying whether they got the cash for a finished cash kaam
func (s *InstantWorkServiceImpl) ConfirmCash(ctx context.Context, candidateID, jobID primitive.ObjectID, received bool) (*InstantJob, error) {
	if err := s.requireJob(ctx, jobID, func(j *InstantJob) bool { return j.CandidateID != nil && *j.CandidateID == candidateID }); err != nil {
		return nil, err
	}
	status := CashNotPaid
	if received {
		status = CashReceived
	}
	job, err := s.repo.SetCashStatus(ctx, jobID, candidateID, status)
	if err != nil {
		return nil, err
	}
	if !received {
		s.notify(notification.CreateNotificationRequest{
			UserID:   job.RecruiterID,
			ActorID:  &candidateID,
			Type:     "instant_job_cash_not_paid",
			Category: notification.CategoryJobs,
			Title:    "Cash payment not received",
			Message: fmt.Sprintf("The worker says they haven't received %s in cash for your %s booking. Please pay them. If you already have, contact support from Help.",
				money.INR(job.AmountPaise), s.skillLabel(ctx, job.Skill)),
			Link:     "/instant-milega?mode=hire",
			Metadata: map[string]interface{}{"job_id": jobID.Hex()},
		})
	}
	s.emailBills(job) // a cash booking is billed once the worker says the cash came (bill_email.go)
	return job, nil
}

// SetCashStatus records the worker's answer on their finished cash kaam: once, or not paid →
// received
func (r *InstantWorkRepositoryImpl) SetCashStatus(ctx context.Context, jobID, candidateID primitive.ObjectID, status string) (*InstantJob, error) {
	return r.moveJob(ctx, `cash_status = ?, cash_reported_at = now()`,
		`id = ? AND candidate_id = ? AND payment_method = ? AND status IN ?
		 AND (cash_status IS NULL OR (cash_status = ? AND ? = ?))`, ErrCashConfirm,
		status, jobID.Hex(), candidateID.Hex(), PaymentCash, statusList([]JobStatus{JobStatusCompleted, JobStatusClosed}),
		CashNotPaid, status, CashReceived)
}
