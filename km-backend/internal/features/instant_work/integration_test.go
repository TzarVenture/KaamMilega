package instant_work

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/database"
	"km-backend/internal/database/pgtest"
	"km-backend/internal/features/payment"
	"km-backend/internal/features/payment/paymenttest"
	"km-backend/internal/features/promo"
	"km-backend/internal/features/user"
	"km-backend/internal/features/wallet"

	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// These tests run the pass and gig rules against real Postgres transactions, constraints and
// PostGIS, on a throwaway schema (see pgtest). They skip when no database is configured.

func TestMain(m *testing.M) { os.Exit(pgtest.Run(m)) }

type stubUsers struct{ user.UserRepository }

// unverifiedUsers are the test users without KYC; everyone else is verified
var unverifiedUsers sync.Map

func (stubUsers) FindUserByID(ctx context.Context, id string) (*user.User, error) {
	u := &user.User{Name: "Ramesh Kumar", Mobile: "9000000000", VerificationStatus: "verified"}
	if _, ok := unverifiedUsers.Load(id); ok {
		u.VerificationStatus = "pending"
	}
	return u, nil
}

type env struct {
	ctx      context.Context
	pg       *database.PostgresDB
	repo     InstantWorkRepository
	svc      *InstantWorkServiceImpl
	wallet   wallet.WalletService
	walletDB wallet.WalletRepository
	coupons  promo.Service
	fake     *paymenttest.Fake
}

func setup(t *testing.T) *env {
	t.Helper()
	pg := pgtest.New(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)

	// Users stay in MongoDB. Nothing here needs them (a dispute only looks up the name and email,
	// and carries on without them), so the wallet gets a client that never connects and gives up fast.
	client, err := mongo.Connect(ctx, options.Client().ApplyURI("mongodb://127.0.0.1:1").SetServerSelectionTimeout(200*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	mdb := &database.MongodbDB{Client: client, Config: &config.Config{}, DB: client.Database("unused")}

	tx := database.NewPgTransactor(pg)
	repo := NewInstantWorkRepository(pg)
	fake := paymenttest.New()
	walletRepo := wallet.NewWalletRepository(pg, tx, mdb)
	walletSvc := wallet.NewWalletService(walletRepo, &config.Config{}, nil, nil, fake, tx)
	coupons := promo.NewService(promo.NewRepository(pg), tx, walletSvc, stubUsers{})
	svc := NewInstantWorkService(repo, stubUsers{}, walletSvc, &config.Config{}, nil, fake, tx, coupons, nil, nil, nil).(*InstantWorkServiceImpl)
	// Each test starts from empty tables, so the rate card the migration adds is put back
	if err := pg.DB.Exec(`INSERT INTO instant_services (code, name, hourly_rate_paise, sort_order) VALUES
		('house_cleaning', 'House cleaning', 14900, 1), ('dishwashing', 'Dishwashing', 11900, 2),
		('laundry_ironing', 'Laundry and ironing', 12900, 3), ('kitchen_prep', 'Kitchen prep', 16900, 4)`).Error; err != nil {
		t.Fatal(err)
	}
	return &env{ctx: ctx, pg: pg, repo: repo, svc: svc, wallet: walletSvc, walletDB: walletRepo, coupons: coupons, fake: fake}
}

func (e *env) exec(t *testing.T, sql string, args ...interface{}) {
	t.Helper()
	if err := e.pg.DB.Exec(sql, args...).Error; err != nil {
		t.Fatal(err)
	}
}

func (e *env) fund(t *testing.T, userID primitive.ObjectID, rupees float64) {
	t.Helper()
	_, _, err := e.wallet.RecordTransaction(e.ctx, wallet.RecordTransactionInput{
		UserID: userID, Type: wallet.TypeCredit, TargetBalance: wallet.BalanceMain, Category: wallet.CategoryTopup,
		Amount: rupees, ReferenceID: "fund:" + primitive.NewObjectID().Hex(), Description: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (e *env) passWithCredits(t *testing.T, userID primitive.ObjectID, credits int) *InstantPass {
	t.Helper()
	e.fund(t, userID, 99)
	pass, _, _, err := e.svc.PurchasePassWithWallet(e.ctx, userID, "")
	if err != nil {
		t.Fatal(err)
	}
	e.workerProfile(t, userID, "house_cleaning")

	if credits != passQuota {
		if err := e.pg.DB.Exec(`UPDATE instant_passes SET quota_remaining = ? WHERE id = ?`, credits, pass.ID.Hex()).Error; err != nil {
			t.Fatal(err)
		}
	}
	return pass
}

func (e *env) openJob(t *testing.T) *InstantJob {
	t.Helper()
	hirer := primitive.NewObjectID()
	e.fund(t, hirer, 500)
	job, err := e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{
		Skill: "house_cleaning", Lat: 19.07, Lng: 72.87, Address: "Andheri East",
	})
	if err != nil {
		t.Fatal(err)
	}
	return job
}

func (e *env) credits(t *testing.T, userID primitive.ObjectID) int {
	t.Helper()
	pass, err := e.repo.GetActivePassByUserID(e.ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if pass == nil {
		return -1
	}
	return pass.QuotaRemaining
}

// claimAll claims each job at the same moment and returns how many claims won
func (e *env) claimAll(worker primitive.ObjectID, jobs ...*InstantJob) (int, []error) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	won := 0
	var errs []error
	for _, j := range jobs {
		wg.Add(1)
		go func(id primitive.ObjectID) {
			defer wg.Done()
			_, err := e.svc.ClaimSpotGig(e.ctx, worker, id)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				won++
			} else {
				errs = append(errs, err)
			}
		}(j.ID)
	}
	wg.Wait()
	return won, errs
}

func TestOneCreditCannotWinTwoGigs(t *testing.T) {
	e := setup(t)
	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, 1)

	won, errs := e.claimAll(worker, e.openJob(t), e.openJob(t))
	if won != 1 {
		t.Fatalf("won %d gigs with one credit, errors %v", won, errs)
	}
	if c := e.credits(t, worker); c != 0 {
		t.Fatalf("credits left %d, want 0", c)
	}
}

func TestWorkerHoldsOneGigAtATime(t *testing.T) {
	e := setup(t)
	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)

	won, errs := e.claimAll(worker, e.openJob(t), e.openJob(t), e.openJob(t))
	if won != 1 {
		t.Fatalf("won %d gigs at once, errors %v", won, errs)
	}
	if c := e.credits(t, worker); c != passQuota-1 {
		t.Fatalf("credits left %d, want %d", c, passQuota-1)
	}
}

func TestFailedClaimKeepsCredit(t *testing.T) {
	e := setup(t)
	worker, rival := primitive.NewObjectID(), primitive.NewObjectID()
	e.passWithCredits(t, worker, 3)
	e.passWithCredits(t, rival, 3)
	job := e.openJob(t)

	if _, err := e.svc.ClaimSpotGig(e.ctx, rival, job.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); !errors.Is(err, ErrGigUnavailable) {
		t.Fatalf("claiming a taken gig: %v", err)
	}
	if c := e.credits(t, worker); c != 3 {
		t.Fatalf("failed claim spent a credit: %d left", c)
	}
}

func TestOnlyOnePassAtOnce(t *testing.T) {
	e := setup(t)
	buyer := primitive.NewObjectID()
	e.fund(t, buyer, 500)

	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _, _, _ = e.svc.PurchasePassWithWallet(e.ctx, buyer, "") }()
	}
	wg.Wait()

	var n int64
	e.pg.DB.Raw(`SELECT count(*) FROM instant_passes WHERE user_id = ?`, buyer.Hex()).Scan(&n)
	if n != 1 {
		t.Fatalf("%d passes created, want 1", n)
	}
	summary, err := e.wallet.GetWalletSummary(e.ctx, buyer.Hex())
	if err != nil {
		t.Fatal(err)
	}
	if summary.MainBalance != 401 {
		t.Fatalf("balance %.2f, want 401 (charged once)", summary.MainBalance)
	}
}

func TestUsedUpPassStillUnlocksAndCanBeReplaced(t *testing.T) {
	e := setup(t)
	buyer := primitive.NewObjectID()
	old := e.passWithCredits(t, buyer, 0)

	if c := e.credits(t, buyer); c != 0 {
		t.Fatalf("a used-up pass should still be current until it expires, got credits %d", c)
	}
	if _, err := e.svc.ToggleAvailability(e.ctx, buyer, ToggleAvailabilityRequest{IsFreeNow: true, Skill: "house_cleaning", Lat: 19.07, Lng: 72.87}); !errors.Is(err, ErrPassQuotaExhausted) {
		t.Fatalf("going free with no credits: %v", err)
	}

	e.fund(t, buyer, 99)
	fresh, _, _, err := e.svc.PurchasePassWithWallet(e.ctx, buyer, "")
	if err != nil {
		t.Fatalf("buying again after credits ran out: %v", err)
	}
	if c := e.credits(t, buyer); c != passQuota {
		t.Fatalf("new pass credits %d", c)
	}
	retired, _ := e.repo.GetPassByID(e.ctx, old.ID)
	if retired.HasActivePass || retired.EndedReason != "replaced" || fresh.ID == old.ID {
		t.Fatalf("old pass not replaced: %+v", retired)
	}

	// With credits left, another purchase is refused
	e.fund(t, buyer, 99)
	if _, _, _, err := e.svc.PurchasePassWithWallet(e.ctx, buyer, ""); !errors.Is(err, ErrPassAlreadyActive) {
		t.Fatalf("second purchase with credits left: %v", err)
	}
}

func TestDisputeRefundTakesBackUnusedPassOnly(t *testing.T) {
	e := setup(t)
	buyer := primitive.NewObjectID()
	e.passWithCredits(t, buyer, passQuota)

	purchase := func() string {
		list, err := e.wallet.GetTransactions(e.ctx, buyer.Hex(), wallet.TransactionQuery{Category: wallet.CategoryPassPurchase})
		if err != nil || len(list.Transactions) == 0 {
			t.Fatalf("pass purchase not in ledger: %v", err)
		}
		return list.Transactions[0].ID
	}
	dispute, err := e.wallet.CreateDispute(e.ctx, buyer.Hex(), wallet.CreateDisputeRequest{
		TransactionID: purchase(), Reason: wallet.DisputeReasonTechnicalFailure, Description: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.wallet.ResolveDispute(e.ctx, dispute.ID.Hex(), primitive.NewObjectID().Hex(), wallet.ResolveDisputeRequest{Action: "approve"}); err != nil {
		t.Fatalf("refunding an unused pass: %v", err)
	}
	if c := e.credits(t, buyer); c != -1 {
		t.Fatalf("refunded pass is still current with %d credits", c)
	}

	// A pass with a credit spent can't be refunded in full
	other := primitive.NewObjectID()
	e.passWithCredits(t, other, passQuota)
	if _, err := e.svc.ClaimSpotGig(e.ctx, other, e.openJob(t).ID); err != nil {
		t.Fatal(err)
	}
	list, _ := e.wallet.GetTransactions(e.ctx, other.Hex(), wallet.TransactionQuery{Category: wallet.CategoryPassPurchase})
	d2, err := e.wallet.CreateDispute(e.ctx, other.Hex(), wallet.CreateDisputeRequest{
		TransactionID: list.Transactions[0].ID, Reason: wallet.DisputeReasonTechnicalFailure, Description: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.wallet.ResolveDispute(e.ctx, d2.ID.Hex(), primitive.NewObjectID().Hex(), wallet.ResolveDisputeRequest{Action: "approve"}); !errors.Is(err, ErrPassUsed) {
		t.Fatalf("refunding a used pass: %v", err)
	}
	summary, _ := e.wallet.GetWalletSummary(e.ctx, other.Hex())
	if summary.MainBalance != 0 {
		t.Fatalf("refused refund still credited ₹%.2f", summary.MainBalance)
	}
}

func TestOnlinePassRefundNeedsUnusedPass(t *testing.T) {
	e := setup(t)
	buyer := primitive.NewObjectID()
	order := &payment.Order{UserID: buyer, RazorpayOrderID: "order_test_" + buyer.Hex(), RazorpayPaymentID: "pay_test"}
	// The pass points at its checkout, so the checkout has to exist
	e.exec(t, `INSERT INTO payment_orders (id, razorpay_order_id, razorpay_payment_id, user_id, purpose, amount_paise, status)
		VALUES (?, ?, ?, ?, 'instant_pass', ?, 'paid')`,
		primitive.NewObjectID().Hex(), order.RazorpayOrderID, order.RazorpayPaymentID, buyer.Hex(), PassPricePaise)
	if err := e.svc.tx.Run(e.ctx, func(ctx context.Context) error { return e.svc.fulfillPass(ctx, order) }); err != nil {
		t.Fatal(err)
	}
	e.workerProfile(t, buyer, "house_cleaning")
	if _, err := e.svc.ClaimSpotGig(e.ctx, buyer, e.openJob(t).ID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.revokePass(e.ctx, order); !errors.Is(err, ErrPassUsed) {
		t.Fatalf("refunding a used online pass: %v", err)
	}
}

// A pass can be refunded only within 24 hours of buying it, and only if it paid for nothing:
// no gig credit spent and no chat the free allowance wouldn't cover (client answer Q5)
func TestPassRefundWindowAndChatUse(t *testing.T) {
	e := setup(t)
	fresh, late, chatted := primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID()
	freshPass := e.passWithCredits(t, fresh, passQuota)
	latePass := e.passWithCredits(t, late, passQuota)
	chattedPass := e.passWithCredits(t, chatted, passQuota)
	e.exec(t, `UPDATE instant_passes SET activated_at = now() - interval '25 hours' WHERE id = ?`, latePass.ID.Hex())
	e.exec(t, `UPDATE instant_passes SET benefit_used_at = now() WHERE id = ?`, chattedPass.ID.Hex())

	if _, err := e.repo.RefundUnusedPass(e.ctx, latePass.ID, true); !errors.Is(err, ErrPassRefundTooLate) {
		t.Fatalf("refunding a 25-hour-old pass: %v", err)
	}
	if _, err := e.repo.RefundUnusedPass(e.ctx, chattedPass.ID, true); !errors.Is(err, ErrPassUsed) {
		t.Fatalf("refunding a pass used for a chat: %v", err)
	}
	if _, err := e.repo.RefundUnusedPass(e.ctx, freshPass.ID, true); err != nil {
		t.Fatalf("refunding an unused pass bought just now: %v", err)
	}
	if e.credits(t, late) != passQuota || e.credits(t, chatted) != passQuota {
		t.Fatal("a refused refund ended the pass")
	}
}

func TestJobLifecycle(t *testing.T) {
	e := setup(t)
	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)
	job := e.openJob(t)
	if job.PayRate != 149 || job.RateType != "hourly" || job.Skill != "house_cleaning" {
		t.Fatalf("rate card not applied: %+v", job)
	}

	if _, err := e.svc.CompleteSpotJob(e.ctx, worker, job.ID, "0000"); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("completing an unclaimed job: %v", err)
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	// Cancelling after the accept is covered in cancel_fee_test.go
	if _, err := e.svc.CloseSpotJob(e.ctx, job.RecruiterID, job.ID); !errors.Is(err, ErrJobNotCompleted) {
		t.Fatalf("closing before completion: %v", err)
	}

	// The hirer sees the start code; the worker never gets it
	hired, _ := e.svc.GetActiveJobForRecruiter(e.ctx, job.RecruiterID)
	if hired.Codes == nil || len(hired.Codes.StartCode) != 4 || hired.Codes.EndCode != "" {
		t.Fatalf("hirer's codes: %+v", hired.Codes)
	}
	mine, _ := e.svc.GetActiveJobForCandidate(e.ctx, worker)
	if b, _ := json.Marshal(mine); strings.Contains(string(b), hired.Codes.StartCode) || strings.Contains(string(b), "code") {
		t.Fatalf("worker's job shows a code: %s", b)
	}

	if _, err := e.svc.CompleteSpotJob(e.ctx, worker, job.ID, hired.Codes.StartCode); !errors.Is(err, ErrNotStarted) {
		t.Fatalf("finishing before starting: %v", err)
	}
	wrong := "1234"
	if wrong == hired.Codes.StartCode {
		wrong = "4321"
	}
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, wrong); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("wrong start code: %v", err)
	}
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode); err != nil {
		t.Fatal(err)
	}
	hired, _ = e.svc.GetActiveJobForRecruiter(e.ctx, job.RecruiterID)
	if hired.Status != JobStatusInProgress || hired.Codes == nil || len(hired.Codes.EndCode) != 4 || hired.Codes.StartCode != "" {
		t.Fatalf("after start: %s %+v", hired.Status, hired.Codes)
	}

	// Worked 95 minutes: billed 105 (15-minute steps) at ₹149 an hour = ₹260.75
	e.exec(t, `UPDATE instant_jobs SET started_at = now() - interval '95 minutes' WHERE id = ?`, job.ID.Hex())
	wrongEnd := "1234"
	if wrongEnd == hired.Codes.EndCode {
		wrongEnd = "4321"
	}
	if _, err := e.svc.CompleteSpotJob(e.ctx, worker, job.ID, wrongEnd); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("wrong end code: %v", err)
	}
	done, err := e.svc.CompleteSpotJob(e.ctx, worker, job.ID, hired.Codes.EndCode)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != JobStatusClosed || done.BilledMinutes != 105 || done.Amount != 260.75 || done.PaidAt == nil {
		t.Fatalf("finished gig: %s %d min ₹%.2f paid=%v", done.Status, done.BilledMinutes, done.Amount, done.PaidAt)
	}
	hirerWallet, _ := e.wallet.GetWalletSummary(e.ctx, job.RecruiterID.Hex())
	workerWallet, _ := e.wallet.GetWalletSummary(e.ctx, worker.Hex())
	if hirerWallet.MainBalance != 500-260.75 || workerWallet.EarningsBalance != 260.75 {
		t.Fatalf("money: hirer main ₹%.2f, worker earnings ₹%.2f", hirerWallet.MainBalance, workerWallet.EarningsBalance)
	}

	// Paid once only
	if _, err := e.svc.CloseSpotJob(e.ctx, job.RecruiterID, job.ID); !errors.Is(err, ErrJobNotCompleted) {
		t.Fatalf("closing a paid job: %v", err)
	}
	if _, err := e.svc.CompleteSpotJob(e.ctx, worker, job.ID, hired.Codes.EndCode); !errors.Is(err, ErrJobWrongState) {
		t.Fatalf("finishing twice: %v", err)
	}
	if hirerWallet, _ = e.wallet.GetWalletSummary(e.ctx, job.RecruiterID.Hex()); hirerWallet.MainBalance != 500-260.75 {
		t.Fatalf("charged twice: ₹%.2f", hirerWallet.MainBalance)
	}

	// Rated once, and the worker's rating follows
	if _, err := e.svc.RateGig(e.ctx, job.RecruiterID, job.ID, 6, ""); !errors.Is(err, ErrRatingInvalid) {
		t.Fatalf("6 stars: %v", err)
	}
	if _, err := e.svc.RateGig(e.ctx, job.RecruiterID, job.ID, 4, "On time, good work"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.RateGig(e.ctx, job.RecruiterID, job.ID, 5, ""); !errors.Is(err, ErrAlreadyRated) {
		t.Fatalf("rating twice: %v", err)
	}
	w, _ := e.repo.GetWorkerByUserID(e.ctx, worker)
	if w == nil || w.TotalGigs != 1 || w.Rating != 4 || w.IsFreeNow {
		t.Fatalf("worker after one gig: %+v", w)
	}

	// A new job can be cancelled while it waits, and the hirer can then post again
	next, err := e.svc.CreateSpotJob(e.ctx, job.RecruiterID, CreateInstantJobRequest{Skill: "house_cleaning", Lat: 19.07, Lng: 72.87, Address: "Andheri East", PayRate: 400})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateSpotJob(e.ctx, job.RecruiterID, CreateInstantJobRequest{Skill: "house_cleaning", Lat: 19.07, Lng: 72.87, Address: "Andheri East", PayRate: 400}); !errors.Is(err, ErrOpenJobExists) {
		t.Fatalf("second open job: %v", err)
	}
	if _, err := e.svc.CancelSpotJob(e.ctx, next.RecruiterID, next.ID); err != nil {
		t.Fatal(err)
	}
}

func TestRadarSkipsExpiredPassesAndShortensNames(t *testing.T) {
	e := setup(t)
	worker := primitive.NewObjectID()
	pass := e.passWithCredits(t, worker, passQuota)
	if _, err := e.svc.ToggleAvailability(e.ctx, worker, ToggleAvailabilityRequest{IsFreeNow: true, Skill: "house_cleaning", HourlyRate: 300, Lat: 19.07, Lng: 72.87}); err != nil {
		t.Fatal(err)
	}
	found, err := e.svc.GetNearbyCandidatesForRecruiter(e.ctx, 72.87, 19.07, 5, "house_cleaning")
	if err != nil || len(found) != 1 || found[0].Name != "Ramesh K." || found[0].Rating != 0 {
		t.Fatalf("radar: %v %+v", err, found)
	}

	past := time.Now().Add(-time.Hour)
	e.exec(t, `UPDATE instant_passes SET activated_at = ?, expires_at = ? WHERE id = ?`, past.Add(-time.Hour), past, pass.ID.Hex())
	_ = e.repo.SyncWorkerPass(e.ctx, worker, passQuota, past)
	found, _ = e.svc.GetNearbyCandidatesForRecruiter(e.ctx, 72.87, 19.07, 5, "house_cleaning")
	if len(found) != 0 {
		t.Fatalf("expired pass still on radar: %+v", found)
	}
}

func TestGigPaidLaterWhenWalletShort(t *testing.T) {
	e := setup(t)
	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)
	hirer := primitive.NewObjectID()

	// A hirer who never added money, then one with too little, can't post
	if _, err := e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{Skill: "dishwashing", Lat: 19.07, Lng: 72.87, Address: "Andheri East"}); apperr.CodeOf(err) != "INSTANT_WALLET_LOW" {
		t.Fatalf("posting with no wallet: %v", err)
	}
	e.fund(t, hirer, 50)
	if _, err := e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{Skill: "dishwashing", Lat: 19.07, Lng: 72.87, Address: "Andheri East"}); apperr.CodeOf(err) != "INSTANT_WALLET_LOW" {
		t.Fatalf("posting with ₹50: %v", err)
	}
	if _, err := e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{Skill: "plumbing", Lat: 19.07, Lng: 72.87, Address: "Andheri East"}); !errors.Is(err, ErrServiceUnknown) {
		t.Fatalf("service not on the rate card: %v", err)
	}
	e.fund(t, hirer, 100) // ₹150: covers one hour
	job, err := e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{Skill: "Dishwashing", Lat: 19.07, Lng: 72.87, Address: "Andheri East", PayRate: 1})
	if err != nil {
		t.Fatal(err)
	}
	e.workerProfile(t, worker, "dishwashing")
	if job.Skill != "dishwashing" || job.PayRate != 119 {
		t.Fatalf("rate card by name: %+v", job)
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	hired, _ := e.svc.GetActiveJobForRecruiter(e.ctx, hirer)
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode); err != nil {
		t.Fatal(err)
	}

	// Just under two hours, billed 2 h (₹298), with ₹150 in the wallet: finished, ₹298 due, still open for the hirer
	e.exec(t, `UPDATE instant_jobs SET started_at = now() - interval '119 minutes' WHERE id = ?`, job.ID.Hex())
	ended, err := e.svc.FinishSpotJob(e.ctx, hirer, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ended.Status != JobStatusCompleted || ended.Amount != 238 || ended.PaidAt != nil {
		t.Fatalf("short wallet: %s ₹%.2f paid=%v", ended.Status, ended.Amount, ended.PaidAt)
	}
	if active, _ := e.svc.GetActiveJobForCandidate(e.ctx, worker); active != nil {
		t.Fatalf("worker still held by an unpaid gig: %+v", active)
	}
	if _, err := e.svc.ToggleAvailability(e.ctx, worker, ToggleAvailabilityRequest{IsFreeNow: true, Skill: "dishwashing", Lat: 19.07, Lng: 72.87}); err != nil {
		t.Fatalf("worker going free while the hirer still owes: %v", err)
	}
	if _, err := e.svc.CloseSpotJob(e.ctx, hirer, job.ID); !errors.Is(err, wallet.ErrInsufficient) {
		t.Fatalf("closing without the money: %v", err)
	}
	if _, err := e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{Skill: "dishwashing", Lat: 19.07, Lng: 72.87, Address: "Andheri East"}); !errors.Is(err, ErrOpenJobExists) {
		t.Fatalf("new job while one is unpaid: %v", err)
	}

	// Topped up: Close pays it
	e.fund(t, hirer, 160)
	closed, err := e.svc.CloseSpotJob(e.ctx, hirer, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	ww, _ := e.wallet.GetWalletSummary(e.ctx, worker.Hex())
	hw, _ := e.wallet.GetWalletSummary(e.ctx, hirer.Hex())
	if closed.Status != JobStatusClosed || ww.EarningsBalance != 238 || hw.MainBalance != 72 {
		t.Fatalf("after paying: %s worker ₹%.2f hirer ₹%.2f", closed.Status, ww.EarningsBalance, hw.MainBalance)
	}

	// Only the hirer can end it from their side
	if _, err := e.svc.FinishSpotJob(e.ctx, worker, job.ID); !errors.Is(err, ErrUnauthorizedJob) {
		t.Fatalf("worker using the hirer's finish: %v", err)
	}
}

// History lists only the caller's ended bookings, newest first, a page at a time
func TestBookingHistory(t *testing.T) {
	e := setup(t)
	worker := primitive.NewObjectID()
	e.passWithCredits(t, worker, passQuota)

	// A paid booking
	job := e.openJob(t)
	hirer := job.RecruiterID
	if _, err := e.svc.ClaimSpotGig(e.ctx, worker, job.ID); err != nil {
		t.Fatal(err)
	}
	hired, _ := e.svc.GetActiveJobForRecruiter(e.ctx, hirer)
	if _, err := e.svc.StartGig(e.ctx, worker, job.ID, hired.Codes.StartCode); err != nil {
		t.Fatal(err)
	}
	hired, _ = e.svc.GetActiveJobForRecruiter(e.ctx, hirer)
	if _, err := e.svc.CompleteSpotJob(e.ctx, worker, job.ID, hired.Codes.EndCode); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.RateGig(e.ctx, hirer, job.ID, 5, "Clean work"); err != nil {
		t.Fatal(err)
	}

	// A cancelled booking, one nobody accepted, then one still open (not history yet)
	book := func() *InstantJob {
		j, err := e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{Skill: "dishwashing", Lat: 19.07, Lng: 72.87, Address: "Andheri East"})
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	cancelled := book()
	if _, err := e.svc.CancelSpotJob(e.ctx, hirer, cancelled.ID); err != nil {
		t.Fatal(err)
	}
	expired := book()
	e.exec(t, `UPDATE instant_jobs SET expires_at = now() - interval '1 minute' WHERE id = ?`, expired.ID.Hex())
	open := book()
	e.exec(t, `UPDATE instant_jobs SET expires_at = now() + interval '1 hour' WHERE id = ?`, open.ID.Hex())
	// Someone else's booking never shows
	e.openJob(t)

	page, err := e.svc.RecruiterHistory(e.ctx, hirer, nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].ID != expired.ID || page.Items[0].Status != JobStatusExpired ||
		page.Items[1].ID != cancelled.ID || page.NextBefore != cancelled.ID.Hex() {
		t.Fatalf("hirer page 1: %+v", page)
	}
	before := cancelled.ID
	page, err = e.svc.RecruiterHistory(e.ctx, hirer, &before, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.NextBefore != "" {
		t.Fatalf("hirer page 2: %+v", page)
	}
	paid := page.Items[0]
	if paid.ID != job.ID || paid.Status != JobStatusClosed || paid.WorkerName != "Ramesh" || paid.ServiceName != "House cleaning" ||
		paid.Amount != 149 || paid.BilledMinutes != 60 || paid.PaidAt == nil || paid.Rating != 5 || paid.Address != "Andheri East" {
		t.Fatalf("paid booking: %+v", paid)
	}

	mine, err := e.svc.CandidateHistory(e.ctx, worker, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(mine.Items) != 1 || mine.Items[0].ID != job.ID || mine.Items[0].HirerName != "Ramesh" || mine.Items[0].Address != "" || mine.Items[0].Amount != 149 {
		t.Fatalf("worker history: %+v", mine)
	}

	// An unknown cursor gives an empty page, not an error
	unknown := primitive.NewObjectID()
	if page, err = e.svc.RecruiterHistory(e.ctx, hirer, &unknown, 20); err != nil || len(page.Items) != 0 {
		t.Fatalf("unknown cursor: %v %+v", err, page)
	}
}

// workerProfile gives the worker a profile for skill near the test bookings, not online: claims
// need the service and a location inside the booking's radius (going online overwrites it)
func (e *env) workerProfile(t *testing.T, userID primitive.ObjectID, skill string) {
	t.Helper()
	e.exec(t, `INSERT INTO instant_workers (id, user_id, active_skill, location)
		VALUES (?, ?, ?, ST_SetSRID(ST_MakePoint(72.871, 19.071), 4326)::geography)
		ON CONFLICT (user_id) DO UPDATE SET active_skill = EXCLUDED.active_skill`, primitive.NewObjectID().Hex(), userID.Hex(), skill)
}