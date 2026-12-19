package instant_work

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"km-backend/internal/access"
	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/features/user"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// kycUsers is a user store for the KYC tests: workers with a complete profile unless changed
type kycUsers struct {
	user.UserRepository
	mu    sync.Mutex
	users map[string]*user.User
}

func (k *kycUsers) FindUserByID(_ context.Context, id string) (*user.User, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if u, ok := k.users[id]; ok {
		c := *u
		return &c, nil
	}
	now := time.Now()
	return &user.User{Name: "Ramesh Kumar", Mobile: "9000000000", OTPVerifiedAt: &now, ProfileImage: "https://cdn/p.jpg"}, nil
}

func (k *kycUsers) set(id primitive.ObjectID, change func(u *user.User)) {
	u, _ := k.FindUserByID(context.Background(), id.Hex())
	change(u)
	k.mu.Lock()
	k.users[id.Hex()] = u
	k.mu.Unlock()
}

// Photos named /api/files/<kind>-<owner hex>-... belong to that owner
func (k *kycUsers) OwnsPrivateFile(_ context.Context, userID, ref, kind string) (bool, error) {
	return strings.HasPrefix(ref, "/api/files/"+kind+"-"+userID), nil
}

type kycEnv struct {
	*env
	kyc   *KYCService
	users *kycUsers
	cfg   *config.Config
}

func setupKYC(t *testing.T) *kycEnv {
	e := setup(t)
	users := &kycUsers{users: map[string]*user.User{}}
	cfg := &config.Config{}
	k := NewKYCService(NewKYCRepository(e.pg), e.repo, users, nil, nil, cfg)
	e.svc.userRepo = users
	e.svc.kyc = k
	// a driving service, to check the licence rule
	e.exec(t, `INSERT INTO instant_services (code, name, hourly_rate_paise, sort_order, kyc_level) VALUES ('driver', 'Driver', 19900, 9, 'full_driving_licence')`)
	return &kycEnv{env: e, kyc: k, users: users, cfg: cfg}
}

func kycPhoto(kind string, owner primitive.ObjectID, n string) string {
	return "/api/files/" + kind + "-" + owner.Hex() + "-" + n
}

func validSubmission(w primitive.ObjectID) SubmitKYCRequest {
	return SubmitKYCRequest{IDType: "aadhaar", IDNumber: "2345 6789 0124", IDFrontFile: kycPhoto("kyc_document", w, "f"),
		IDBackFile: kycPhoto("kyc_document", w, "b"), SelfieFile: kycPhoto("kyc_selfie", w, "s")}
}

func codes(el *Eligibility) []string {
	out := []string{}
	for _, r := range el.Reasons {
		out = append(out, r.Code)
	}
	return out
}

func (e *kycEnv) eligibility(t *testing.T, w primitive.ObjectID, skill string) *Eligibility {
	t.Helper()
	el, err := e.svc.WorkerEligibility(e.ctx, w, skill)
	if err != nil {
		t.Fatal(err)
	}
	return el
}

func (e *kycEnv) decide(t *testing.T, w primitive.ObjectID, action, reason string) *KYCRecord {
	t.Helper()
	_, after, err := e.kyc.Decide(e.ctx, primitive.NewObjectID(), w, KYCDecisionRequest{Action: action, Reason: reason})
	if err != nil {
		t.Fatal(err)
	}
	return after
}

func wantCodes(t *testing.T, el *Eligibility, want ...string) {
	t.Helper()
	got := strings.Join(codes(el), ",")
	if got != strings.Join(want, ",") {
		t.Fatalf("reasons = %s, want %s", got, strings.Join(want, ","))
	}
	if el.CanGoOnline != (len(want) == 0) {
		t.Fatalf("can_go_online = %v with reasons %s", el.CanGoOnline, got)
	}
}

func TestValidAadhaarExportAndLast4(t *testing.T) {
	if _, err := last4("aadhaar", "2345 6789 0123"); err == nil {
		t.Fatal("bad checksum accepted")
	}
	if got, err := last4("aadhaar", "2345-6789-0124"); err != nil || got != "0124" {
		t.Fatalf("last4 = %q %v", got, err)
	}
	if got, err := last4("pan", "abcde1234f"); err != nil || got != "234F" {
		t.Fatalf("pan last4 = %q %v", got, err)
	}
	if _, err := last4("pan", "ABCDE12345"); err == nil {
		t.Fatal("bad PAN accepted")
	}
}

func TestKYCFullLifecycle(t *testing.T) {
	e := setupKYC(t)
	w := primitive.NewObjectID()
	e.passWithCredits(t, w, passQuota)

	wantCodes(t, e.eligibility(t, w, "house_cleaning"), ReasonKYCMissing)

	if _, err := e.kyc.Submit(e.ctx, w, validSubmission(w)); err != nil {
		t.Fatal(err)
	}
	wantCodes(t, e.eligibility(t, w, "house_cleaning"), ReasonKYCPending)
	// No second submission while waiting
	if _, err := e.kyc.Submit(e.ctx, w, validSubmission(w)); !errors.Is(err, ErrKYCInProgress) {
		t.Fatalf("resubmit while pending: %v", err)
	}

	e.decide(t, w, "reject", "photo is blurred")
	el := e.eligibility(t, w, "house_cleaning")
	wantCodes(t, el, ReasonKYCRejected)
	if !strings.Contains(el.Reasons[0].Message, "photo is blurred") {
		t.Fatalf("worker should see the reason: %q", el.Reasons[0].Message)
	}
	st, _ := e.kyc.Status(e.ctx, w)
	if st.Status != KYCRejected || st.Reason != "photo is blurred" || !st.CanSubmit {
		t.Fatalf("status = %+v", st)
	}

	// Resubmit, ask again, resubmit, approve
	if _, err := e.kyc.Submit(e.ctx, w, validSubmission(w)); err != nil {
		t.Fatal(err)
	}
	e.decide(t, w, "resubmit", "selfie must show your face")
	wantCodes(t, e.eligibility(t, w, "house_cleaning"), ReasonKYCResubmit)
	if _, err := e.kyc.Submit(e.ctx, w, validSubmission(w)); err != nil {
		t.Fatal(err)
	}
	rec := e.decide(t, w, "approve", "")
	if rec.ExpiresAt == nil || rec.ExpiresAt.Before(time.Now().Add(700*24*time.Hour)) {
		t.Fatalf("default expiry should be ~2 years: %v", rec.ExpiresAt)
	}
	wantCodes(t, e.eligibility(t, w, "house_cleaning"))
	wantCodes(t, e.eligibility(t, w, "dishwashing")) // full works for every full service
	st, _ = e.kyc.Status(e.ctx, w)
	if st.Level != KYCLevelFull || st.IDLast4 != "0124" {
		t.Fatalf("status = %+v", st)
	}

	// Expired
	e.exec(t, `UPDATE instant_worker_kyc SET expires_at = now() - interval '1 day' WHERE user_id = ?`, w.Hex())
	wantCodes(t, e.eligibility(t, w, "house_cleaning"), ReasonKYCExpired)
	if _, err := e.kyc.Submit(e.ctx, w, validSubmission(w)); err != nil {
		t.Fatalf("an expired KYC can be sent again: %v", err)
	}
}

func TestKYCSubmitChecksDocuments(t *testing.T) {
	e := setupKYC(t)
	w := primitive.NewObjectID()
	other := primitive.NewObjectID()

	req := validSubmission(w)
	req.SelfieFile = kycPhoto("kyc_selfie", other, "s") // someone else's photo
	if _, err := e.kyc.Submit(e.ctx, w, req); !errors.Is(err, ErrKYCDocument) {
		t.Fatalf("someone else's selfie: %v", err)
	}
	req = validSubmission(w)
	req.IDBackFile = ""
	if _, err := e.kyc.Submit(e.ctx, w, req); apperr.CodeOf(err) != "KYC_DOCUMENT_REQUIRED" {
		t.Fatalf("Aadhaar without back: %v", err)
	}
	req = validSubmission(w)
	req.DLNumber = "MH0120190012345"
	req.DLExpiresOn = "2020-01-01"
	if _, err := e.kyc.Submit(e.ctx, w, req); apperr.CodeOf(err) != "KYC_DL_EXPIRY_INVALID" {
		t.Fatalf("expired licence: %v", err)
	}
	var stored int64
	e.pg.DB.Raw(`SELECT count(*) FROM instant_worker_kyc`).Scan(&stored)
	if stored != 0 {
		t.Fatal("nothing should be stored")
	}
}

func TestKYCBasicServiceAndAccountChecks(t *testing.T) {
	e := setupKYC(t)
	e.exec(t, `UPDATE instant_services SET kyc_level = 'basic' WHERE code = 'laundry_ironing'`)
	w := primitive.NewObjectID()
	e.passWithCredits(t, w, passQuota)

	wantCodes(t, e.eligibility(t, w, "laundry_ironing")) // basic: no ID needed
	wantCodes(t, e.eligibility(t, w, "house_cleaning"), ReasonKYCMissing)

	e.users.set(w, func(u *user.User) { u.ProfileImage = ""; u.OTPVerifiedAt = nil })
	wantCodes(t, e.eligibility(t, w, "laundry_ironing"), ReasonMobileNotVerified, ReasonProfileIncomplete)

	e.users.set(w, func(u *user.User) { u.AccountStatus = user.AccountSuspended })
	el := e.eligibility(t, w, "laundry_ironing")
	if codes(el)[0] != ReasonAccountSuspended || el.CanGoOnline {
		t.Fatalf("suspended: %v", codes(el))
	}
}

func TestKYCPassReasonsAllAtOnce(t *testing.T) {
	e := setupKYC(t)
	w := primitive.NewObjectID()
	wantCodes(t, e.eligibility(t, w, "house_cleaning"), ReasonKYCMissing, ReasonPassRequired)

	e.passWithCredits(t, w, 0)
	wantCodes(t, e.eligibility(t, w, "house_cleaning"), ReasonKYCMissing, ReasonPassQuotaExhausted)

	e.exec(t, `UPDATE instant_passes SET activated_at = now() - interval '31 days', expires_at = now() - interval '1 hour' WHERE user_id = ?`, w.Hex())
	wantCodes(t, e.eligibility(t, w, "house_cleaning"), ReasonKYCMissing, ReasonPassExpired)
}

func TestKYCPassNeverApproves(t *testing.T) {
	e := setupKYC(t)
	w := primitive.NewObjectID()
	e.passWithCredits(t, w, passQuota)
	if st, _ := e.kyc.Status(e.ctx, w); st.Status != KYCNotSubmitted || st.Level == KYCLevelFull {
		t.Fatalf("buying a pass must not approve KYC: %+v", st)
	}
}

func TestKYCDrivingService(t *testing.T) {
	e := setupKYC(t)
	w := primitive.NewObjectID()
	e.passWithCredits(t, w, passQuota)
	if _, err := e.kyc.Submit(e.ctx, w, validSubmission(w)); err != nil {
		t.Fatal(err)
	}
	e.decide(t, w, "approve", "")
	wantCodes(t, e.eligibility(t, w, "driver"), ReasonDrivingLicence)

	// Send again with a licence (once the ID check has expired the worker may resubmit)
	e.exec(t, `UPDATE instant_worker_kyc SET expires_at = now() - interval '1 second' WHERE user_id = ?`, w.Hex())
	req := validSubmission(w)
	req.DLNumber, req.DLExpiresOn = "MH01 2019 0012345", time.Now().AddDate(1, 0, 0).Format(time.DateOnly)
	req.DLFrontFile, req.DLBackFile = kycPhoto("kyc_document", w, "dlf"), kycPhoto("kyc_document", w, "dlb")
	if _, err := e.kyc.Submit(e.ctx, w, req); err != nil {
		t.Fatal(err)
	}
	rec := e.decide(t, w, "approve", "")
	if rec.DLExpiresAt == nil || rec.DLLast4 != "2345" {
		t.Fatalf("licence not kept: %+v", rec)
	}
	wantCodes(t, e.eligibility(t, w, "driver"))

	e.exec(t, `UPDATE instant_worker_kyc SET dl_expires_at = now() - interval '1 day' WHERE user_id = ?`, w.Hex())
	wantCodes(t, e.eligibility(t, w, "driver"), ReasonDrivingLicence)
	wantCodes(t, e.eligibility(t, w, "house_cleaning")) // other services still fine
}

func TestKYCLegacyVerifiedCountsAsFull(t *testing.T) {
	e := setupKYC(t)
	w := primitive.NewObjectID()
	e.passWithCredits(t, w, passQuota)
	e.users.set(w, func(u *user.User) { u.VerificationStatus = "verified" })
	wantCodes(t, e.eligibility(t, w, "house_cleaning"))
	wantCodes(t, e.eligibility(t, w, "driver"), ReasonDrivingLicence)

	expert := primitive.NewObjectID()
	e.passWithCredits(t, expert, passQuota)
	e.users.set(expert, func(u *user.User) { u.ExpertApprovalStatus = user.ExpertStatusApproved })
	wantCodes(t, e.eligibility(t, expert, "house_cleaning"))
}

func TestKYCSelfReviewBlocked(t *testing.T) {
	e := setupKYC(t)
	w := primitive.NewObjectID()
	if _, err := e.kyc.Submit(e.ctx, w, validSubmission(w)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.kyc.Decide(e.ctx, w, w, KYCDecisionRequest{Action: "approve"}); !errors.Is(err, ErrKYCSelfReview) {
		t.Fatalf("self approval: %v", err)
	}
	if _, err := e.kyc.Detail(e.ctx, w, w); !errors.Is(err, ErrKYCSelfReview) {
		t.Fatalf("self view: %v", err)
	}
	// The database refuses it too
	if err := e.pg.DB.Exec(`UPDATE instant_worker_kyc SET reviewed_by = user_id WHERE user_id = ?`, w.Hex()).Error; err == nil {
		t.Fatal("database allowed a self review")
	}
	if _, _, err := e.kyc.Decide(e.ctx, primitive.NewObjectID(), w, KYCDecisionRequest{Action: "reject"}); !errors.Is(err, ErrKYCReasonRequired) {
		t.Fatalf("reject without reason: %v", err)
	}
}

func TestKYCDetailMovesToUnderReviewAndDecidedOnce(t *testing.T) {
	e := setupKYC(t)
	w := primitive.NewObjectID()
	if _, err := e.kyc.Submit(e.ctx, w, validSubmission(w)); err != nil {
		t.Fatal(err)
	}
	d, err := e.kyc.Detail(e.ctx, primitive.NewObjectID(), w)
	if err != nil || d.Status != KYCUnderReview {
		t.Fatalf("detail: %+v %v", d, err)
	}
	page, err := e.kyc.Queue(e.ctx, KYCUnderReview, 1, 10)
	if err != nil || page.Total != 1 || page.Items[0].UserID != w {
		t.Fatalf("queue: %+v %v", page, err)
	}
	e.decide(t, w, "approve", "")
	if _, _, err := e.kyc.Decide(e.ctx, primitive.NewObjectID(), w, KYCDecisionRequest{Action: "reject", Reason: "x"}); !errors.Is(err, ErrKYCWrongState) {
		t.Fatalf("second decision: %v", err)
	}
}

func TestGoOnlineAndClaimUseTheCheck(t *testing.T) {
	e := setupKYC(t)
	w := primitive.NewObjectID()
	e.passWithCredits(t, w, passQuota)
	on := ToggleAvailabilityRequest{IsFreeNow: true, Skill: "house_cleaning", Lat: 19.07, Lng: 72.87}

	_, err := e.svc.ToggleAvailability(e.ctx, w, on)
	var el *EligibilityError
	if !errors.Is(err, ErrVerificationRequired) || !errors.As(err, &el) || el.Reasons[0].Code != ReasonKYCMissing {
		t.Fatalf("go online without KYC: %v", err)
	}
	if apperr.CodeOf(err) != "INSTANT_VERIFICATION_REQUIRED" {
		t.Fatalf("the old error code must stay: %q", apperr.CodeOf(err))
	}

	// A booking can't be accepted without KYC either (the pass helper placed the worker in range)
	job := e.openJob(t)
	if _, err := e.svc.ClaimSpotGig(e.ctx, w, job.ID); !errors.Is(err, ErrVerificationRequired) {
		t.Fatalf("accept without KYC: %v", err)
	}
	if e.credits(t, w) != passQuota {
		t.Fatal("no credit may be spent on a refused accept")
	}

	if _, err := e.kyc.Submit(e.ctx, w, validSubmission(w)); err != nil {
		t.Fatal(err)
	}
	e.decide(t, w, "approve", "")
	if _, err := e.svc.ToggleAvailability(e.ctx, w, on); err != nil {
		t.Fatalf("go online after approval: %v", err)
	}
	if _, err := e.svc.ClaimSpotGig(e.ctx, w, job.ID); err != nil {
		t.Fatalf("accept after approval: %v", err)
	}
}

func TestKYCOptionalSwitchReportsButDoesNotBlock(t *testing.T) {
	e := setupKYC(t)
	e.cfg.InstantKYCOptional = true
	w := primitive.NewObjectID()
	e.passWithCredits(t, w, passQuota)
	el := e.eligibility(t, w, "house_cleaning")
	if !el.CanGoOnline || len(el.Reasons) != 1 || el.Reasons[0].Blocking {
		t.Fatalf("test switch: %+v", el)
	}
	if _, err := e.svc.ToggleAvailability(e.ctx, w, ToggleAvailabilityRequest{IsFreeNow: true, Skill: "house_cleaning", Lat: 19.07, Lng: 72.87}); err != nil {
		t.Fatalf("go online with the switch off: %v", err)
	}
	// The basic level (mobile, profile) is relaxed too; a suspension never is
	e.users.set(w, func(u *user.User) { u.ProfileImage = "" })
	if el := e.eligibility(t, w, "house_cleaning"); !el.CanGoOnline || len(el.Reasons) != 2 {
		t.Fatalf("profile reason should be reported, not blocking: %+v", el)
	}
	e.users.set(w, func(u *user.User) { u.AccountStatus = user.AccountSuspended })
	if el := e.eligibility(t, w, "house_cleaning"); el.CanGoOnline {
		t.Fatal("a suspended account must never go online")
	}
}

// The admin routes need workers.verify and every decision lands in the audit log
func TestKYCAdminPermissionAndAudit(t *testing.T) {
	e := setupKYC(t)
	w := primitive.NewObjectID()
	if _, err := e.kyc.Submit(e.ctx, w, validSubmission(w)); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var audit []access.Entry
	access.SetAuditWriter(func(_ context.Context, en access.Entry) error {
		mu.Lock()
		audit = append(audit, en)
		mu.Unlock()
		return nil
	})
	verifier, support := primitive.NewObjectID().Hex(), primitive.NewObjectID().Hex()
	access.SetResolver(func(_ context.Context, id string) (access.Grant, error) {
		if id == verifier {
			return access.Grant{StaffID: "s1", RoleKey: "verification_agent", Perms: []access.Permission{access.WorkersVerify}}, nil
		}
		return access.Grant{StaffID: "s2", RoleKey: "support_agent", Perms: []access.Permission{access.UsersView}}, nil
	})
	t.Cleanup(func() { access.SetResolver(nil); access.SetAuditWriter(nil) })

	ctrl := NewKYCController(e.kyc, e.svc)
	app := fiber.New()
	fakeStaffSessions(t, "kyc-secret")
	app.Put("/admin/:userId/decision", access.StaffAuth(), access.RequirePermission(access.WorkersVerify), ctrl.Decide)
	put := func(who string) int {
		body, _ := json.Marshal(KYCDecisionRequest{Action: "approve"})
		req := httptest.NewRequest("PUT", "/admin/"+w.Hex()+"/decision", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: access.StaffCookie, Value: staffCookie(t, "kyc-secret", who)})
		resp, err := app.Test(req, 10000)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode
	}

	if code := put(support); code != fiber.StatusForbidden {
		t.Fatalf("support agent: %d", code)
	}
	if code := put(verifier); code != fiber.StatusOK {
		t.Fatalf("verifier: %d", code)
	}
	mu.Lock()
	defer mu.Unlock()
	found := false
	for _, en := range audit {
		if en.Action == "instant_kyc.verified" && en.TargetID == w.Hex() && strings.Contains(string(en.After), `"verified"`) {
			found = true
		}
	}
	if !found {
		t.Fatalf("no audit row for the approval: %+v", audit)
	}
}

// A worker online without valid KYC (it expired mid-shift) is skipped and taken offline; the
// booking goes to the next qualified worker straight away
func TestOfferSkipsWorkerWhoseKYCLapsed(t *testing.T) {
	e := setupKYC(t)
	// Both go online as hand-verified; then the nearest one loses it (as if KYC lapsed)
	lapsed, ok := primitive.NewObjectID(), primitive.NewObjectID()
	e.users.set(lapsed, func(u *user.User) { u.VerificationStatus = "verified" })
	e.users.set(ok, func(u *user.User) { u.VerificationStatus = "verified" })
	e.freeWorkerAs(t, lapsed, 19.071, 72.871)
	e.freeWorkerAs(t, ok, 19.09, 72.89)
	e.users.set(lapsed, func(u *user.User) { u.VerificationStatus = "" })

	job := e.openJob(t)
	if offeredTo(job) != ok {
		t.Fatalf("offer went to %v, want the qualified worker", job.OfferedTo)
	}
	var free bool
	e.pg.DB.Raw(`SELECT is_free_now FROM instant_workers WHERE user_id = ?`, lapsed.Hex()).Scan(&free)
	if free {
		t.Fatal("the worker without KYC should be taken offline")
	}
}

func (e *kycEnv) freeWorkerAs(t *testing.T, w primitive.ObjectID, lat, lng float64) {
	t.Helper()
	e.passWithCredits(t, w, passQuota)
	if _, err := e.svc.ToggleAvailability(e.ctx, w, ToggleAvailabilityRequest{IsFreeNow: true, Skill: "house_cleaning", Lat: lat, Lng: lng}); err != nil {
		t.Fatal(err)
	}
}

// A recruiter's verified company is not worker KYC
func TestKYCCompanyVerificationIsNotWorkerKYC(t *testing.T) {
	e := setupKYC(t)
	w := primitive.NewObjectID()
	e.passWithCredits(t, w, passQuota)
	e.users.set(w, func(u *user.User) { u.VerificationStatus = "verified"; u.CompanyName = "Acme Pvt Ltd" })
	wantCodes(t, e.eligibility(t, w, "house_cleaning"), ReasonKYCMissing)
}
