package instant_work

import (
	"context"
	"errors"
	"testing"
	"time"

	"km-backend/internal/features/payment"
	"km-backend/internal/features/promo"
	"km-backend/internal/features/wallet"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func (e *env) fundBonus(t *testing.T, userID primitive.ObjectID, rupees float64) {
	t.Helper()
	_, _, err := e.wallet.RecordTransaction(e.ctx, wallet.RecordTransactionInput{
		UserID: userID, Type: wallet.TypeCredit, TargetBalance: wallet.BalanceBonus, Category: wallet.CategoryCashback,
		Amount: rupees, ReferenceID: "bonus:" + primitive.NewObjectID().Hex(), Description: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (e *env) mainBonus(t *testing.T, userID primitive.ObjectID) (main, bonus float64) {
	t.Helper()
	s, err := e.wallet.GetWalletSummary(e.ctx, userID.Hex())
	if err != nil {
		t.Fatal(err)
	}
	return s.MainBalance, s.BonusBalance
}

func (e *env) refundable(t *testing.T, userID primitive.ObjectID) bool {
	t.Helper()
	st, err := e.svc.GetCandidateStatus(e.ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if st.PassRefundable != (st.PassRefundableUntil != nil) {
		t.Fatalf("pass_refundable %v but until %v", st.PassRefundable, st.PassRefundableUntil)
	}
	return st.PassRefundable
}

// A wallet-bought pass comes back to the balances it was paid from: all main, split, all bonus
func TestRefundPassFromWallet(t *testing.T) {
	e := setup(t)
	cases := []struct {
		name        string
		main, bonus float64
	}{
		{"all main", 99, 0},
		{"split", 69, 30},
		{"all bonus", 0, 99},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buyer := primitive.NewObjectID()
			if c.main > 0 {
				e.fund(t, buyer, c.main)
			}
			if c.bonus > 0 {
				e.fundBonus(t, buyer, c.bonus)
			}
			if _, _, _, err := e.svc.PurchasePassWithWallet(e.ctx, buyer, ""); err != nil {
				t.Fatal(err)
			}
			e.workerProfile(t, buyer, "house_cleaning")
			if !e.refundable(t, buyer) {
				t.Fatal("a new, unused pass should be refundable")
			}

			got, err := e.svc.RefundPass(e.ctx, buyer)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != PassRefundDone || got.RefundTo != "wallet" || got.AmountINR != 99 ||
				got.MainINR != c.main || got.BonusINR != c.bonus {
				t.Fatalf("refund %+v", got)
			}
			if got.Pass == nil || got.Pass.HasActivePass || got.Pass.EndedReason != "refunded" {
				t.Fatalf("pass after refund %+v", got.Pass)
			}
			if m, b := e.mainBonus(t, buyer); m != c.main || b != c.bonus {
				t.Fatalf("balances main %v bonus %v, want %v / %v", m, b, c.main, c.bonus)
			}
			if e.credits(t, buyer) != -1 || e.refundable(t, buyer) {
				t.Fatal("refunded pass is still current")
			}

			// A second tap finds no pass and pays nothing more
			if _, err := e.svc.RefundPass(e.ctx, buyer); !errors.Is(err, ErrNoPassToRefund) {
				t.Fatalf("second refund: %v", err)
			}
			if m, b := e.mainBonus(t, buyer); m != c.main || b != c.bonus {
				t.Fatalf("second refund moved money: %v / %v", m, b)
			}

			// The worker can buy again with the refunded money
			if _, _, _, err := e.svc.PurchasePassWithWallet(e.ctx, buyer, ""); err != nil {
				t.Fatalf("buying again after a refund: %v", err)
			}
		})
	}
}

// Used, late and missing passes are refused, and nothing changes
func TestRefundPassRefusals(t *testing.T) {
	e := setup(t)
	if _, err := e.svc.RefundPass(e.ctx, primitive.NewObjectID()); !errors.Is(err, ErrNoPassToRefund) {
		t.Fatalf("no pass: %v", err)
	}

	used, late, chatted := primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID()
	e.passWithCredits(t, used, passQuota)
	latePass := e.passWithCredits(t, late, passQuota)
	chattedPass := e.passWithCredits(t, chatted, passQuota)
	if _, err := e.svc.ClaimSpotGig(e.ctx, used, e.openJob(t).ID); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `UPDATE instant_passes SET activated_at = now() - interval '25 hours' WHERE id = ?`, latePass.ID.Hex())
	e.exec(t, `UPDATE instant_passes SET benefit_used_at = now() WHERE id = ?`, chattedPass.ID.Hex())

	for _, c := range []struct {
		name string
		user primitive.ObjectID
		want error
	}{
		{"credit spent", used, ErrPassUsed},
		{"25 hours old", late, ErrPassRefundTooLate},
		{"chat used", chatted, ErrPassUsed},
	} {
		if e.refundable(t, c.user) {
			t.Fatalf("%s: shown as refundable", c.name)
		}
		if _, err := e.svc.RefundPass(e.ctx, c.user); !errors.Is(err, c.want) {
			t.Fatalf("%s: %v, want %v", c.name, err, c.want)
		}
		if m, _ := e.mainBonus(t, c.user); m != 0 {
			t.Fatalf("%s: refused refund credited ₹%v", c.name, m)
		}
		if e.credits(t, c.user) == -1 {
			t.Fatalf("%s: refused refund ended the pass", c.name)
		}
	}
}

func (e *env) onlinePass(t *testing.T, buyer primitive.ObjectID, code string) (*InstantPass, string) {
	t.Helper()
	e.fake.OnCreate = func(ctx context.Context, o *payment.Order) error {
		return e.pg.DB.WithContext(ctx).Exec(`INSERT INTO payment_orders (id, razorpay_order_id, user_id, purpose, amount_paise, status)
			VALUES (?, ?, ?, ?, ?, 'created')`, o.ID.Hex(), o.RazorpayOrderID, o.UserID.Hex(), string(o.Purpose), o.AmountPaise).Error
	}
	checkout, err := e.svc.CreatePassOrder(e.ctx, buyer, code)
	if err != nil {
		t.Fatal(err)
	}
	pass, err := e.svc.VerifyPassPayment(e.ctx, buyer, VerifyPassPaymentRequest{RazorpayOrderID: checkout.OrderID, RazorpayPaymentID: "pay_test"})
	if err != nil {
		t.Fatal(err)
	}
	e.workerProfile(t, buyer, "house_cleaning")
	return pass, checkout.OrderID
}

// A Razorpay pass goes back to the card or UPI: the order is queued for refund and the pass ends
func TestRefundPassOnline(t *testing.T) {
	e := setup(t)
	buyer := primitive.NewObjectID()
	_, orderID := e.onlinePass(t, buyer, "")

	got, err := e.svc.RefundPass(e.ctx, buyer)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != PassRefundProcessing || got.RefundTo != "original_payment" || got.AmountINR != 99 {
		t.Fatalf("refund %+v", got)
	}
	if len(e.fake.Refunds) != 1 || e.fake.Refunds[0] != orderID || e.fake.Orders[orderID].Status != payment.StatusRefundDue {
		t.Fatalf("order not queued for refund: %v", e.fake.Refunds)
	}
	if e.credits(t, buyer) != -1 {
		t.Fatal("refunded online pass is still current")
	}
	if m, b := e.mainBonus(t, buyer); m != 0 || b != 0 {
		t.Fatalf("online refund touched the wallet: %v / %v", m, b)
	}
}

// Coupon cashback already spent blocks the refund; nothing is ended or queued
func TestRefundPassCashbackSpent(t *testing.T) {
	e := setup(t)
	twenty := 20.0
	e.passCoupon(t, promo.CouponInput{Code: "BACK20", Kind: promo.KindCashback, ValueType: promo.ValueFlat, Amount: &twenty})
	buyer := primitive.NewObjectID()
	e.onlinePass(t, buyer, "BACK20")
	if _, _, err := e.wallet.RecordTransaction(e.ctx, wallet.RecordTransactionInput{
		UserID: buyer, Type: wallet.TypeDebit, TargetBalance: wallet.BalanceBonus, Category: wallet.CategoryEventTicket,
		Amount: 20, ReferenceID: "spend:" + buyer.Hex(), Description: "test",
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.RefundPass(e.ctx, buyer); !errors.Is(err, promo.ErrCashbackSpent) {
		t.Fatalf("refund with spent cashback: %v", err)
	}
	if len(e.fake.Refunds) != 0 || e.credits(t, buyer) != passQuota {
		t.Fatal("refused refund still ended the pass or queued a refund")
	}
}

func (e *env) passPurchaseTx(t *testing.T, buyer primitive.ObjectID) string {
	t.Helper()
	list, err := e.wallet.GetTransactions(e.ctx, buyer.Hex(), wallet.TransactionQuery{Category: wallet.CategoryPassPurchase})
	if err != nil || len(list.Transactions) == 0 {
		t.Fatalf("pass purchase not in ledger: %v", err)
	}
	return list.Transactions[0].ID
}

func (e *env) dispute(buyer primitive.ObjectID, txID string) (*wallet.WalletDispute, error) {
	return e.wallet.CreateDispute(e.ctx, buyer.Hex(), wallet.CreateDisputeRequest{
		TransactionID: txID, Reason: wallet.DisputeReasonTechnicalFailure, Description: "test",
	})
}

// A wallet pass is paid back once: through the app or through a dispute, never both
func TestRefundPassAndDisputeNeverBothPay(t *testing.T) {
	e := setup(t)

	// Self-refund first: the purchase can't be disputed any more
	first := primitive.NewObjectID()
	e.passWithCredits(t, first, passQuota)
	txID := e.passPurchaseTx(t, first)
	if _, err := e.svc.RefundPass(e.ctx, first); err != nil {
		t.Fatal(err)
	}
	if _, err := e.dispute(first, txID); !errors.Is(err, wallet.ErrDisputeNotEligible) {
		t.Fatalf("dispute after a self-refund: %v", err)
	}

	// An open dispute, or one part-approved as goodwill, blocks the self-refund
	second := primitive.NewObjectID()
	e.passWithCredits(t, second, passQuota)
	d, err := e.dispute(second, e.passPurchaseTx(t, second))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.RefundPass(e.ctx, second); !errors.Is(err, wallet.ErrRefundDisputeOpen) {
		t.Fatalf("self-refund with an open dispute: %v", err)
	}
	ten := 10.0
	if _, _, err := e.wallet.ResolveDispute(e.ctx, d.ID.Hex(), primitive.NewObjectID().Hex(),
		wallet.ResolveDisputeRequest{Action: "approve", RefundAmount: &ten}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.RefundPass(e.ctx, second); !errors.Is(err, wallet.ErrRefundDisputeOpen) {
		t.Fatalf("self-refund after a goodwill refund: %v", err)
	}
	if m, _ := e.mainBonus(t, second); m != 10 {
		t.Fatalf("main %v, want only the ₹10 goodwill", m)
	}
	if e.credits(t, second) != passQuota {
		t.Fatal("refused self-refund ended the pass")
	}
}

func TestPassRefundableUntil(t *testing.T) {
	now := time.Now()
	p := &InstantPass{HasActivePass: true, QuotaTotal: 10, QuotaRemaining: 10, ActivatedAt: now.Add(-time.Hour)}
	if u := passRefundableUntil(p, now); u == nil || !u.Equal(p.ActivatedAt.Add(24*time.Hour)) {
		t.Fatalf("until %v", u)
	}
	if passRefundableUntil(p, now.Add(23*time.Hour)) != nil {
		t.Fatal("refundable after 24 hours")
	}
	p.QuotaRemaining = 9
	if passRefundableUntil(p, now) != nil {
		t.Fatal("refundable with a credit spent")
	}
}
