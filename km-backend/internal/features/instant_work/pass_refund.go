package instant_work

import (
	"context"
	"log"
	"time"

	"km-backend/internal/common/apperr"
	"km-backend/internal/common/money"
	"km-backend/internal/features/notification"
	"km-backend/internal/features/wallet"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// G12: a worker refunds their own InstantPass from the app. The rules are the ones admins already
// use (client answer Q5): bought less than 24 hours ago and not used at all (no kaam credit spent,
// no chat the pass paid for). It is automatic, with no admin step, and the money goes back the way
// it was paid: wallet money to the wallet at once (bonus credit back to bonus), a Razorpay payment
// back to the card or UPI (the bank takes 5-7 working days).

const passRefundWindow = 24 * time.Hour

// Refund statuses the app shows
const (
	PassRefundDone       = "refunded"          // money is back in the wallet
	PassRefundProcessing = "refund_processing" // sent to Razorpay, reaches the bank in 5-7 working days
)

var (
	ErrNoPassToRefund      = apperr.New("PASS_NOT_FOUND", "you don't have an InstantPass to refund")
	ErrPassAlreadyRefunded = apperr.New("PASS_ALREADY_REFUNDED", "this InstantPass has already been refunded")
)

// PassRefundResponse is the answer to POST /pass/refund
type PassRefundResponse struct {
	Status        string                        `json:"status"`     // refunded or refund_processing
	RefundTo      string                        `json:"refund_to"`  // wallet or original_payment
	AmountINR     float64                       `json:"amount_inr"` // total given back
	MainINR       float64                       `json:"main_inr"`   // wallet refunds: part back to the main balance
	BonusINR      float64                       `json:"bonus_inr"`  // wallet refunds: part back as bonus credit
	Pass          *InstantPass                  `json:"pass"`
	WalletSummary *wallet.WalletSummaryResponse `json:"wallet_summary,omitempty"`
	Message       string                        `json:"message"`
}

// passRefundableUntil is when the pass stops being refundable, or nil if it can't be refunded
// now. It mirrors the checks in RefundUnusedPass, which stay the final word.
func passRefundableUntil(p *InstantPass, now time.Time) *time.Time {
	if p == nil || !p.HasActivePass || p.QuotaRemaining != p.QuotaTotal || p.BenefitUsedAt != nil {
		return nil
	}
	until := p.ActivatedAt.Add(passRefundWindow)
	if !now.Before(until) {
		return nil
	}
	return &until
}

// RefundPass refunds the worker's current pass. The pass ends, the worker goes offline, any
// coupon use is given back (refused with COUPON_CASHBACK_SPENT if its cashback was spent), and
// the money goes back the way it was paid. Everything happens in one transaction.
func (s *InstantWorkServiceImpl) RefundPass(ctx context.Context, userID primitive.ObjectID) (*PassRefundResponse, error) {
	pass, err := s.repo.GetActivePassByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if pass == nil {
		return nil, ErrNoPassToRefund
	}

	resp := &PassRefundResponse{}
	online := pass.RazorpayOrderID != ""
	err = s.tx.Run(ctx, func(ctx context.Context) error {
		*resp = PassRefundResponse{}
		if err := s.endRefundedPass(ctx, pass.ID, true); err != nil {
			return err
		}
		if online {
			// Claims the paid order, so an admin refund from Payments can't pay it out again
			order, err := s.payments.MarkRefundDue(ctx, pass.RazorpayOrderID, 0, "worker refunded the InstantPass from the app")
			if err != nil {
				return err
			}
			resp.Status, resp.RefundTo = PassRefundProcessing, "original_payment"
			resp.AmountINR = money.ToRupees(order.AmountPaise)
			return nil
		}
		back, err := s.walletService.RefundSpend(ctx, userID, passRef(pass.ID)+":pay", "Refund for your InstantPass")
		if err != nil {
			return err
		}
		resp.Status, resp.RefundTo = PassRefundDone, "wallet"
		resp.MainINR, resp.BonusINR = money.ToRupees(back.MainPaise), money.ToRupees(back.BonusPaise)
		resp.AmountINR = money.ToRupees(back.MainPaise + back.BonusPaise)
		return nil
	})
	if err != nil {
		return nil, err
	}

	if online {
		// After the commit; the payments recovery job retries if this fails
		if err := s.payments.ProcessRefundByRazorpayOrder(ctx, pass.RazorpayOrderID); err != nil {
			log.Printf("[instant_work] pass %s: refund will be retried: %v", pass.ID.Hex(), err)
		}
		resp.Message = "Your InstantPass is cancelled. " + money.INR(money.ToPaise(resp.AmountINR)) +
			" will reach your bank account or UPI in 5-7 working days."
	} else {
		resp.Message = "Your InstantPass is cancelled and " + money.INR(money.ToPaise(resp.AmountINR)) + " is back in your wallet."
	}
	if resp.Pass, err = s.repo.GetPassByID(ctx, pass.ID); err != nil {
		return nil, err
	}
	if summary, err := s.walletService.GetWalletSummary(ctx, userID.Hex()); err == nil {
		resp.WalletSummary = summary
	}
	refundKey := "pass_refunded_wallet"
	if online {
		refundKey = "pass_refunded_bank"
	}
	go s.notifyPassRefunded(userID, refundKey, money.INR(money.ToPaise(resp.AmountINR)))
	return resp, nil
}

func (s *InstantWorkServiceImpl) notifyPassRefunded(userID primitive.ObjectID, key, amount string) {
	if s.notifService == nil {
		return
	}
	_, _ = s.notifService.CreateNotification(context.Background(), notification.InstantRequest(key, map[string]string{"amount": amount},
		notification.CreateNotificationRequest{UserID: userID, Category: notification.CategorySystem, Link: "/wallet"}))
}
