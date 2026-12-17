package instant_work

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/features/file"
	"km-backend/internal/features/user"
	"km-backend/internal/storage"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Worker KYC for Instant Milega. Two levels:
//   - basic: a mobile verified by OTP, a name and photo on the profile, an active account
//   - full: basic plus a government ID, a selfie and staff approval
//
// Each service says which level it needs (instant_services.kyc_level); driving services also
// need an approved driving licence. KYC is separate from the InstantPass: buying a pass never
// approves KYC. A worker hand-marked verification_status "verified", or an approved Expert,
// counts as full without a submission (they were checked before this flow existed).
//
// Today every submission waits for staff review (ManualVerifier). DigiLocker or an aggregator
// (Setu, Digio, IDfy) can later plug in as an IDVerifier that decides some submissions itself.

const (
	KYCLevelBasic          = "basic"
	KYCLevelFull           = "full"
	KYCLevelDrivingLicence = "full_driving_licence"

	KYCNotSubmitted         = "not_submitted"
	KYCPending              = "pending"
	KYCUnderReview          = "under_review"
	KYCVerified             = "verified"
	KYCRejected             = "rejected"
	KYCResubmissionRequired = "resubmission_required"
	KYCExpired              = "expired"

	kycIDValidity      = 2 * 365 * 24 * time.Hour // client default: an ID check lasts 2 years
	maxKYCReasonLength = 500
	kycQueuePageMax    = 100
)

var kycIDTypes = map[string]string{
	"aadhaar": "Aadhaar", "pan": "PAN card", "voter_id": "Voter ID", "passport": "Passport", "driving_licence": "Driving licence",
}

var (
	ErrKYCInvalid        = apperr.New("KYC_INVALID", "check your KYC details")
	ErrKYCDocument       = apperr.New("KYC_DOCUMENT_REQUIRED", "upload the photos of your ID and a selfie from this account")
	ErrKYCInProgress     = apperr.New("KYC_ALREADY_SUBMITTED", "your KYC is already being checked or is verified")
	ErrKYCNotFound       = apperr.New("KYC_NOT_FOUND", "no KYC submission for this worker")
	ErrKYCWrongState     = apperr.New("KYC_WRONG_STATE", "this KYC was already decided. Refresh and try again")
	ErrKYCSelfReview     = apperr.New("KYC_SELF_REVIEW", "you can't review your own KYC")
	ErrKYCReasonRequired = apperr.New("KYC_REASON_REQUIRED", "write a reason the worker will see")
)

// KYCRecord is a worker's latest submission and its review
type KYCRecord struct {
	UserID      primitive.ObjectID  `json:"user_id"`
	Status      string              `json:"status"`
	IDType      string              `json:"id_type"`
	IDLast4     string              `json:"id_last4"`
	IDFrontFile string              `json:"id_front_file"`
	IDBackFile  string              `json:"id_back_file,omitempty"`
	SelfieFile  string              `json:"selfie_file"`
	DLLast4     string              `json:"dl_last4,omitempty"`
	DLFrontFile string              `json:"dl_front_file,omitempty"`
	DLBackFile  string              `json:"dl_back_file,omitempty"`
	DLExpiresOn string              `json:"dl_expires_on,omitempty"`
	Verifier    string              `json:"verifier"`
	SubmittedAt time.Time           `json:"submitted_at"`
	ReviewedAt  *time.Time          `json:"reviewed_at,omitempty"`
	ReviewedBy  *primitive.ObjectID `json:"reviewed_by,omitempty"`
	Reason      string              `json:"reason,omitempty"`
	ExpiresAt   *time.Time          `json:"expires_at,omitempty"`
	DLExpiresAt *time.Time          `json:"dl_expires_at,omitempty"`
	UpdatedAt   time.Time           `json:"updated_at"`
}

// effectiveStatus is the status with expiry applied
func (r *KYCRecord) effectiveStatus(now time.Time) string {
	if r == nil {
		return KYCNotSubmitted
	}
	if r.Status == KYCVerified && r.ExpiresAt != nil && !now.Before(*r.ExpiresAt) {
		return KYCExpired
	}
	return r.Status
}

// drivingLicenceValid: an approved, unexpired licence
func (r *KYCRecord) drivingLicenceValid(now time.Time) bool {
	return r != nil && r.effectiveStatus(now) == KYCVerified && r.DLFrontFile != "" &&
		r.DLExpiresAt != nil && now.Before(*r.DLExpiresAt)
}

// SubmitKYCRequest is what the worker sends. Only the last 4 characters of each number are kept.
type SubmitKYCRequest struct {
	IDType      string `json:"id_type"`   // aadhaar | pan | voter_id | passport | driving_licence
	IDNumber    string `json:"id_number"` // the full number, checked and cut to its last 4
	IDFrontFile string `json:"id_front_file"`
	IDBackFile  string `json:"id_back_file"` // needed for Aadhaar, Voter ID and driving licence
	SelfieFile  string `json:"selfie_file"`
	// Driving licence, for driving services (all or none)
	DLNumber    string `json:"dl_number"`
	DLFrontFile string `json:"dl_front_file"`
	DLBackFile  string `json:"dl_back_file"`
	DLExpiresOn string `json:"dl_expires_on"` // YYYY-MM-DD, the date printed on the licence
}

// KYCStatusResponse is the worker's own view
type KYCStatusResponse struct {
	Status         string     `json:"status"`
	Level          string     `json:"level"` // none | basic | full
	DrivingLicence bool       `json:"driving_licence"`
	Legacy         bool       `json:"legacy_verified"` // verified before this flow (hand-marked or Expert)
	Reason         string     `json:"reason,omitempty"`
	CanSubmit      bool       `json:"can_submit"`
	IDType         string     `json:"id_type,omitempty"`
	IDLast4        string     `json:"id_last4,omitempty"`
	DLLast4        string     `json:"dl_last4,omitempty"`
	SubmittedAt    *time.Time `json:"submitted_at,omitempty"`
	ReviewedAt     *time.Time `json:"reviewed_at,omitempty"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
	DLExpiresAt    *time.Time `json:"dl_expires_at,omitempty"`
	BasicMissing   []string   `json:"basic_missing"` // reason codes still open for basic
	KYCRequired    bool       `json:"kyc_required"`  // false only on test servers
}

// EligibilityReason is one thing stopping the worker, with a machine code and a plain message
type EligibilityReason struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Blocking bool   `json:"blocking"` // false: reported only (KYC on a test server with INSTANT_KYC_REQUIRED=false)
}

// Eligibility answers "can I go online / accept kaam for this service"
type Eligibility struct {
	Skill       string              `json:"skill"`
	KYCLevel    string              `json:"kyc_level"` // what the service needs
	CanGoOnline bool                `json:"can_go_online"`
	KYCStatus   string              `json:"kyc_status"`
	Reasons     []EligibilityReason `json:"reasons"`
}

// Reason codes from the eligibility check
const (
	ReasonAccountSuspended   = "ACCOUNT_SUSPENDED"
	ReasonMobileNotVerified  = "MOBILE_NOT_VERIFIED"
	ReasonProfileIncomplete  = "PROFILE_INCOMPLETE"
	ReasonKYCMissing         = "KYC_MISSING"
	ReasonKYCPending         = "KYC_PENDING"
	ReasonKYCRejected        = "KYC_REJECTED"
	ReasonKYCResubmit        = "KYC_RESUBMISSION_REQUIRED"
	ReasonKYCExpired         = "KYC_EXPIRED"
	ReasonDrivingLicence     = "DRIVING_LICENCE_REQUIRED"
	ReasonPassRequired       = "PASS_REQUIRED"
	ReasonPassExpired        = "PASS_EXPIRED"
	ReasonPassQuotaExhausted = "PASS_QUOTA_EXHAUSTED"
)

// IDVerifier is the first check on a new submission. ManualVerifier sends everything to staff;
// a DigiLocker or aggregator verifier can later approve or reject some submissions itself.
type IDVerifier interface {
	Name() string
	// Check returns KYCPending to leave the submission for staff, or KYCVerified / KYCRejected
	// (with a reason the worker sees) when it decided
	Check(ctx context.Context, rec *KYCRecord) (status, reason string, err error)
}

// ManualVerifier leaves every submission for staff review
type ManualVerifier struct{}

func (ManualVerifier) Name() string { return "manual" }
func (ManualVerifier) Check(context.Context, *KYCRecord) (string, string, error) {
	return KYCPending, "", nil
}

// kycFiles finds an uploaded file by its /api/files/{id} reference
type kycFiles interface {
	GetFile(ctx context.Context, fileID string) (*file.File, error)
}

// KYCService runs worker KYC and the eligibility check
type KYCService struct {
	repo     KYCRepository
	instant  InstantWorkRepository
	users    user.UserRepository
	files    kycFiles
	store    storage.Storage
	cfg      *config.Config
	verifier IDVerifier
	now      func() time.Time
}

func NewKYCService(repo KYCRepository, instant InstantWorkRepository, users user.UserRepository,
	files file.FileService, store storage.Storage, cfg *config.Config) *KYCService {
	return &KYCService{repo: repo, instant: instant, users: users, files: files, store: store, cfg: cfg,
		verifier: ManualVerifier{}, now: time.Now}
}

// InstallKYC gives the Instant service its KYC check (fx.Invoke)
func InstallKYC(svc InstantWorkService, k *KYCService) {
	if impl, ok := svc.(*InstantWorkServiceImpl); ok {
		impl.kyc = k
	}
}

func (k *KYCService) required() bool { return k.cfg == nil || !k.cfg.InstantKYCOptional }

// legacyVerified: checked by hand before this flow, or an approved Expert. verification_status
// is also what company verification sets on a recruiter, so it only counts for users without a
// company: a verified company is not a checked worker.
func legacyVerified(u *user.User) bool {
	if u == nil {
		return false
	}
	handChecked := u.VerificationStatus == "verified" && strings.TrimSpace(u.CompanyName) == ""
	return handChecked || u.ExpertApprovalStatus == user.ExpertStatusApproved
}

// basicReasons are the account checks every service needs (level basic)
func basicReasons(u *user.User, now time.Time) []EligibilityReason {
	var out []EligibilityReason
	if u == nil || (u.AccountStatus == user.AccountSuspended && (u.SuspendedUntil == nil || now.Before(*u.SuspendedUntil))) || u.AccountStatus == user.AccountDeleted ||
		u.AccountStatus == user.AccountDeactivated || u.AccountStatus == user.AccountPendingDeletion {
		msg := "your account is not active. Contact support"
		if u != nil && u.AccountStatus == user.AccountSuspended && u.SuspendedUntil != nil && now.Before(*u.SuspendedUntil) {
			msg = "your account is suspended until " + u.SuspendedUntil.Format("2 Jan 2006")
		}
		out = append(out, EligibilityReason{Code: ReasonAccountSuspended, Message: msg, Blocking: true})
		if u == nil {
			return out
		}
	}
	if strings.TrimSpace(u.Mobile) == "" || u.OTPVerifiedAt == nil {
		out = append(out, EligibilityReason{Code: ReasonMobileNotVerified, Message: "verify your mobile number with an OTP", Blocking: true})
	}
	if displayName(u, "") == "" || strings.TrimSpace(u.ProfileImage) == "" {
		out = append(out, EligibilityReason{Code: ReasonProfileIncomplete, Message: "add your name and a profile photo", Blocking: true})
	}
	return out
}

// kycReasons are what stops the worker at a full / driving-licence level
func kycReasons(u *user.User, rec *KYCRecord, level string, now time.Time) []EligibilityReason {
	if level == KYCLevelBasic {
		return nil
	}
	var out []EligibilityReason
	full := legacyVerified(u) || rec.effectiveStatus(now) == KYCVerified
	if !full {
		switch rec.effectiveStatus(now) {
		case KYCNotSubmitted:
			out = append(out, EligibilityReason{Code: ReasonKYCMissing, Message: "send your ID and a selfie to get verified"})
		case KYCPending, KYCUnderReview:
			out = append(out, EligibilityReason{Code: ReasonKYCPending, Message: "your KYC is being checked. This usually takes a day"})
		case KYCRejected:
			out = append(out, EligibilityReason{Code: ReasonKYCRejected, Message: "your KYC was not approved: " + rec.Reason})
		case KYCResubmissionRequired:
			out = append(out, EligibilityReason{Code: ReasonKYCResubmit, Message: "send your KYC again: " + rec.Reason})
		case KYCExpired:
			out = append(out, EligibilityReason{Code: ReasonKYCExpired, Message: "your KYC has expired. Send your ID again"})
		}
	}
	if level == KYCLevelDrivingLicence && !rec.drivingLicenceValid(now) {
		msg := "this service needs an approved driving licence"
		if rec != nil && rec.DLExpiresAt != nil && !now.Before(*rec.DLExpiresAt) {
			msg = "your driving licence has expired. Send the new one"
		}
		out = append(out, EligibilityReason{Code: ReasonDrivingLicence, Message: msg})
	}
	return out
}

// Check works out every reason the worker can't take kaam in the service right now. The pass is
// included only when withPass is set (go-online and the eligibility screen; claiming spends a
// credit inside its own transaction).
func (k *KYCService) Check(ctx context.Context, userID primitive.ObjectID, svc *InstantService, withPass bool) (*Eligibility, error) {
	now := k.now()
	u, err := k.users.FindUserByID(ctx, userID.Hex())
	if err != nil {
		return nil, err
	}
	level, err := k.repo.ServiceKYCLevel(ctx, svc.Code)
	if err != nil {
		return nil, err
	}
	rec, err := k.repo.GetKYC(ctx, userID)
	if err != nil {
		return nil, err
	}
	el := &Eligibility{Skill: svc.Code, KYCLevel: level, KYCStatus: rec.effectiveStatus(now), Reasons: []EligibilityReason{}}
	if rec == nil && legacyVerified(u) {
		el.KYCStatus = KYCVerified
	}
	for _, r := range basicReasons(u, now) {
		// Mobile and profile are the basic KYC level: the test switch relaxes them too, never a suspension
		r.Blocking = r.Code == ReasonAccountSuspended || k.required()
		el.Reasons = append(el.Reasons, r)
	}
	for _, r := range kycReasons(u, rec, level, now) {
		r.Blocking = k.required()
		el.Reasons = append(el.Reasons, r)
	}
	if withPass {
		pass, err := k.instant.GetActivePassByUserID(ctx, userID)
		if err != nil {
			return nil, err
		}
		switch {
		case pass == nil:
			last, err := k.repo.LastPassExpiry(ctx, userID)
			if err != nil {
				return nil, err
			}
			if last != nil {
				el.Reasons = append(el.Reasons, EligibilityReason{Code: ReasonPassExpired, Message: "your InstantPass has expired. Buy a new pass", Blocking: true})
			} else {
				el.Reasons = append(el.Reasons, EligibilityReason{Code: ReasonPassRequired, Message: "buy an InstantPass to get kaam", Blocking: true})
			}
		case pass.QuotaRemaining <= 0:
			el.Reasons = append(el.Reasons, EligibilityReason{Code: ReasonPassQuotaExhausted, Message: "your InstantPass has no kaam credits left. Buy a new pass", Blocking: true})
		}
	}
	el.CanGoOnline = true
	for _, r := range el.Reasons {
		if r.Blocking {
			el.CanGoOnline = false
		}
	}
	return el, nil
}

// blocked tells whether any reason other than the pass blocks (the pass keeps its own errors)
func (el *Eligibility) blockedByAccountOrKYC() bool {
	for _, r := range el.Reasons {
		if r.Blocking && r.Code != ReasonPassRequired && r.Code != ReasonPassExpired && r.Code != ReasonPassQuotaExhausted {
			return true
		}
	}
	return false
}

// Status is the worker's own KYC view
func (k *KYCService) Status(ctx context.Context, userID primitive.ObjectID) (*KYCStatusResponse, error) {
	now := k.now()
	u, err := k.users.FindUserByID(ctx, userID.Hex())
	if err != nil {
		return nil, err
	}
	rec, err := k.repo.GetKYC(ctx, userID)
	if err != nil {
		return nil, err
	}
	st := rec.effectiveStatus(now)
	resp := &KYCStatusResponse{Status: st, Level: "none", BasicMissing: []string{}, KYCRequired: k.required()}
	for _, r := range basicReasons(u, now) {
		resp.BasicMissing = append(resp.BasicMissing, r.Code)
	}
	if len(resp.BasicMissing) == 0 {
		resp.Level = KYCLevelBasic
	}
	resp.Legacy = legacyVerified(u)
	if rec == nil && resp.Legacy {
		resp.Status = KYCVerified
	}
	if resp.Level == KYCLevelBasic && (st == KYCVerified || resp.Legacy) {
		resp.Level = KYCLevelFull
	}
	resp.DrivingLicence = rec.drivingLicenceValid(now)
	resp.CanSubmit = canResubmit(st)
	if rec != nil {
		resp.IDType, resp.IDLast4, resp.DLLast4 = rec.IDType, rec.IDLast4, rec.DLLast4
		resp.SubmittedAt, resp.ReviewedAt, resp.ExpiresAt, resp.DLExpiresAt = &rec.SubmittedAt, rec.ReviewedAt, rec.ExpiresAt, rec.DLExpiresAt
		if st == KYCRejected || st == KYCResubmissionRequired {
			resp.Reason = rec.Reason
		}
	}
	return resp, nil
}

func canResubmit(st string) bool {
	return st == KYCNotSubmitted || st == KYCRejected || st == KYCResubmissionRequired || st == KYCExpired
}

// last4 checks an ID number for its type and returns its last 4 characters
func last4(idType, number string) (string, error) {
	n := strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(number)))
	ok := false
	switch idType {
	case "aadhaar":
		ok = user.ValidAadhaar(n)
	case "pan":
		ok = len(n) == 10 && isPAN(n)
	default: // voter ID, passport, licence: letters and digits, sensible length
		ok = len(n) >= 6 && len(n) <= 20 && alnum(n)
	}
	if !ok {
		return "", apperr.New("KYC_ID_NUMBER_INVALID", fmt.Sprintf("enter a valid %s number", kycIDTypes[idType]))
	}
	return n[len(n)-4:], nil
}

func alnum(s string) bool {
	for _, c := range s {
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func isPAN(s string) bool {
	for i, c := range s {
		letter := c >= 'A' && c <= 'Z'
		digit := c >= '0' && c <= '9'
		if (i < 5 || i == 9) && !letter || (i >= 5 && i < 9) && !digit {
			return false
		}
	}
	return true
}

// ownsFile: ref is this user's private upload of kind
func (k *KYCService) ownsFile(ctx context.Context, userID primitive.ObjectID, ref, kind string) (bool, error) {
	if ref == "" {
		return false, nil
	}
	return k.users.OwnsPrivateFile(ctx, userID.Hex(), ref, kind)
}

// Submit saves a new KYC submission. It waits for staff unless the verifier decides it.
func (k *KYCService) Submit(ctx context.Context, userID primitive.ObjectID, req SubmitKYCRequest) (*KYCStatusResponse, error) {
	idType := strings.ToLower(strings.TrimSpace(req.IDType))
	if _, ok := kycIDTypes[idType]; !ok {
		return nil, apperr.New("KYC_ID_TYPE_INVALID", "choose Aadhaar, PAN, Voter ID, passport or driving licence")
	}
	idLast4, err := last4(idType, req.IDNumber)
	if err != nil {
		return nil, err
	}
	needsBack := idType == "aadhaar" || idType == "voter_id" || idType == "driving_licence"
	rec := &KYCRecord{UserID: userID, IDType: idType, IDLast4: idLast4, IDFrontFile: strings.TrimSpace(req.IDFrontFile),
		IDBackFile: strings.TrimSpace(req.IDBackFile), SelfieFile: strings.TrimSpace(req.SelfieFile), Verifier: k.verifier.Name()}
	if needsBack && rec.IDBackFile == "" {
		return nil, apperr.New("KYC_DOCUMENT_REQUIRED", "upload the back of your "+kycIDTypes[idType]+" too")
	}

	dlGiven := strings.TrimSpace(req.DLNumber) != "" || req.DLFrontFile != "" || req.DLBackFile != "" || req.DLExpiresOn != ""
	if dlGiven {
		if rec.DLLast4, err = last4("driving_licence", req.DLNumber); err != nil {
			return nil, err
		}
		exp, err := time.Parse(time.DateOnly, strings.TrimSpace(req.DLExpiresOn))
		if err != nil || !exp.After(k.now()) {
			return nil, apperr.New("KYC_DL_EXPIRY_INVALID", "enter the licence's valid-till date. An expired licence can't be used")
		}
		if req.DLFrontFile == "" || req.DLBackFile == "" {
			return nil, apperr.New("KYC_DOCUMENT_REQUIRED", "upload the front and back of your driving licence")
		}
		rec.DLFrontFile, rec.DLBackFile, rec.DLExpiresOn = strings.TrimSpace(req.DLFrontFile), strings.TrimSpace(req.DLBackFile), exp.Format(time.DateOnly)
	}

	// Every photo must be this worker's own private upload of the right kind
	checks := []struct{ ref, kind string }{{rec.IDFrontFile, "kyc_document"}, {rec.SelfieFile, "kyc_selfie"}}
	for _, ref := range []string{rec.IDBackFile, rec.DLFrontFile, rec.DLBackFile} {
		if ref != "" {
			checks = append(checks, struct{ ref, kind string }{ref, "kyc_document"})
		}
	}
	for _, c := range checks {
		ok, err := k.ownsFile(ctx, userID, c.ref, c.kind)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrKYCDocument
		}
	}

	saved, err := k.repo.SaveSubmission(ctx, rec)
	if err != nil {
		return nil, err
	}
	if !saved {
		return nil, ErrKYCInProgress
	}
	// An automatic checker (DigiLocker later) may decide straight away; manual leaves it pending
	if status, reason, err := k.verifier.Check(ctx, rec); err == nil && status != KYCPending {
		_, _ = k.decide(ctx, nil, userID, status, reason, nil, k.verifier.Name())
	}
	return k.Status(ctx, userID)
}

// KYCQueueItem is one row of the staff queue
type KYCQueueItem struct {
	KYCRecord
	EffectiveStatus string `json:"effective_status"`
	Name            string `json:"name"`
	Mobile          string `json:"mobile"`
}

// KYCQueuePage is a page of the staff queue
type KYCQueuePage struct {
	Items []KYCQueueItem `json:"items"`
	Total int64          `json:"total"`
	Page  int            `json:"page"`
	Limit int            `json:"limit"`
}

// Queue lists submissions for staff, oldest first (status "" is all)
func (k *KYCService) Queue(ctx context.Context, status string, page, limit int) (*KYCQueuePage, error) {
	switch status {
	case "", KYCPending, KYCUnderReview, KYCVerified, KYCRejected, KYCResubmissionRequired, KYCExpired:
	default:
		return nil, apperr.New("KYC_STATUS_INVALID", "unknown status filter")
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > kycQueuePageMax {
		limit = 20
	}
	rows, total, err := k.repo.ListKYC(ctx, status, limit, (page-1)*limit)
	if err != nil {
		return nil, err
	}
	now := k.now()
	out := &KYCQueuePage{Items: make([]KYCQueueItem, 0, len(rows)), Total: total, Page: page, Limit: limit}
	for _, r := range rows {
		item := KYCQueueItem{KYCRecord: r, EffectiveStatus: r.effectiveStatus(now)}
		if u, err := k.users.FindUserByID(ctx, r.UserID.Hex()); err == nil && u != nil {
			item.Name, item.Mobile = displayName(u, ""), u.Mobile
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// KYCDocumentLink is a short-lived link to one photo
type KYCDocumentLink struct {
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// KYCDetail is one submission with links to its photos
type KYCDetail struct {
	KYCQueueItem
	Documents []KYCDocumentLink `json:"documents"`
}

// Detail opens a submission for review: a pending one moves to under_review
func (k *KYCService) Detail(ctx context.Context, reviewerID, workerID primitive.ObjectID) (*KYCDetail, error) {
	rec, err := k.repo.GetKYC(ctx, workerID)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, ErrKYCNotFound
	}
	if reviewerID == workerID {
		return nil, ErrKYCSelfReview
	}
	if rec.Status == KYCPending {
		if moved, err := k.repo.MoveKYC(ctx, workerID, []string{KYCPending}, KYCDecisionRow{Status: KYCUnderReview, ReviewedBy: &reviewerID}); err != nil {
			return nil, err
		} else if moved != nil {
			rec = moved
		}
	}
	d := &KYCDetail{KYCQueueItem: KYCQueueItem{KYCRecord: *rec, EffectiveStatus: rec.effectiveStatus(k.now())}, Documents: []KYCDocumentLink{}}
	if u, err := k.users.FindUserByID(ctx, workerID.Hex()); err == nil && u != nil {
		d.Name, d.Mobile = displayName(u, ""), u.Mobile
	}
	for _, doc := range []struct{ name, ref string }{
		{"ID front", rec.IDFrontFile}, {"ID back", rec.IDBackFile}, {"Selfie", rec.SelfieFile},
		{"Driving licence front", rec.DLFrontFile}, {"Driving licence back", rec.DLBackFile},
	} {
		if doc.ref == "" || k.files == nil || k.store == nil {
			continue
		}
		f, err := k.files.GetFile(ctx, strings.TrimPrefix(doc.ref, "/api/files/"))
		if err != nil || f == nil || f.Key == "" || f.UploadedBy != workerID {
			continue
		}
		url, err := k.store.SignedURL(ctx, f.Key, "", false, storage.SignedLinkTTL)
		if err != nil {
			return nil, err
		}
		d.Documents = append(d.Documents, KYCDocumentLink{Name: doc.name, URL: url, ExpiresAt: k.now().Add(storage.SignedLinkTTL)})
	}
	return d, nil
}

// KYCDecisionRequest is a staff decision
type KYCDecisionRequest struct {
	Action    string `json:"action"`     // approve | reject | resubmit
	Reason    string `json:"reason"`     // needed for reject and resubmit; the worker sees it
	ExpiresOn string `json:"expires_on"` // optional YYYY-MM-DD for the ID check; default 2 years
}

// Decide records a staff decision. It returns the record before and after, for the audit log.
func (k *KYCService) Decide(ctx context.Context, reviewerID, workerID primitive.ObjectID, req KYCDecisionRequest) (before, after *KYCRecord, err error) {
	if reviewerID == workerID {
		return nil, nil, ErrKYCSelfReview
	}
	reason := strings.TrimSpace(req.Reason)
	if utf8.RuneCountInString(reason) > maxKYCReasonLength {
		return nil, nil, apperr.New("KYC_REASON_TOO_LONG", fmt.Sprintf("keep the reason under %d characters", maxKYCReasonLength))
	}
	var status string
	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "approve":
		status = KYCVerified
	case "reject":
		status = KYCRejected
	case "resubmit":
		status = KYCResubmissionRequired
	default:
		return nil, nil, apperr.New("KYC_ACTION_INVALID", "choose approve, reject or resubmit")
	}
	if status != KYCVerified && reason == "" {
		return nil, nil, ErrKYCReasonRequired
	}
	var expires *time.Time
	if req.ExpiresOn != "" {
		t, err := time.Parse(time.DateOnly, req.ExpiresOn)
		if err != nil || !t.After(k.now()) {
			return nil, nil, apperr.New("KYC_EXPIRY_INVALID", "choose a future expiry date")
		}
		expires = &t
	}
	if before, err = k.repo.GetKYC(ctx, workerID); err != nil {
		return nil, nil, err
	}
	if before == nil {
		return nil, nil, ErrKYCNotFound
	}
	after, err = k.decide(ctx, &reviewerID, workerID, status, reason, expires, "")
	return before, after, err
}

func (k *KYCService) decide(ctx context.Context, reviewer *primitive.ObjectID, workerID primitive.ObjectID, status, reason string, expires *time.Time, verifier string) (*KYCRecord, error) {
	row := KYCDecisionRow{Status: status, ReviewedBy: reviewer, Reason: reason, Verifier: verifier}
	if status == KYCVerified {
		at := k.now().Add(kycIDValidity)
		if expires != nil {
			at = *expires
		}
		row.ExpiresAt = &at
		cur, err := k.repo.GetKYC(ctx, workerID)
		if err != nil {
			return nil, err
		}
		if cur != nil && cur.DLExpiresOn != "" {
			// The licence lasts until the end of the date printed on it
			dl, err := time.ParseInLocation(time.DateOnly, cur.DLExpiresOn, time.UTC)
			if err == nil {
				dl = dl.Add(24 * time.Hour)
				row.DLExpiresAt = &dl
			}
		}
		if reviewer == nil {
			// The database only accepts a verified row with a reviewer: automatic approvals
			// will need one once a provider plugs in. Until then they stay with staff.
			return nil, nil
		}
	}
	rec, err := k.repo.MoveKYC(ctx, workerID, []string{KYCPending, KYCUnderReview}, row)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, ErrKYCWrongState
	}
	return rec, nil
}

// SetServiceLevel changes what a service needs (staff with catalog.manage)
func (k *KYCService) SetServiceLevel(ctx context.Context, code, level string) error {
	switch level {
	case KYCLevelBasic, KYCLevelFull, KYCLevelDrivingLicence:
	default:
		return apperr.New("KYC_LEVEL_INVALID", "choose basic, full or full_driving_licence")
	}
	ok, err := k.repo.SetServiceKYCLevel(ctx, strings.ToLower(strings.TrimSpace(code)), level)
	if err != nil {
		return err
	}
	if !ok {
		return ErrServiceUnknown
	}
	return nil
}

// EligibilityError keeps the INSTANT_VERIFICATION_REQUIRED code apps already handle and adds
// every reason, so the app can show what to fix
type EligibilityError struct {
	Reasons []EligibilityReason
}

func (e *EligibilityError) Error() string {
	for _, r := range e.Reasons {
		if r.Blocking {
			return r.Message
		}
	}
	return ErrVerificationRequired.Error()
}

func (e *EligibilityError) Unwrap() error { return ErrVerificationRequired }

// kycAllows is the account and KYC part of the eligibility check, shared by going online and
// accepting kaam. The pass keeps its own checks and errors there.
func (s *InstantWorkServiceImpl) kycAllows(ctx context.Context, userID primitive.ObjectID, u *user.User, svc *InstantService) error {
	if s.kyc == nil {
		// Not wired (some unit tests): the check from before KYC existed
		if !legacyVerified(u) {
			return ErrVerificationRequired
		}
		return nil
	}
	el, err := s.kyc.Check(ctx, userID, svc, false)
	if err != nil {
		return err
	}
	if el.blockedByAccountOrKYC() {
		return &EligibilityError{Reasons: el.Reasons}
	}
	return nil
}

// WorkerEligibility is GET /eligibility?skill=: every reason the worker can't go online or
// accept kaam in the service, at once
func (s *InstantWorkServiceImpl) WorkerEligibility(ctx context.Context, userID primitive.ObjectID, skill string) (*Eligibility, error) {
	svc, err := s.service(ctx, skill)
	if err != nil {
		return nil, err
	}
	if s.kyc == nil {
		return nil, fmt.Errorf("instant work: KYC not installed")
	}
	return s.kyc.Check(ctx, userID, svc, true)
}

// maxOfferSkips is how many unqualified workers one offer round may take offline before it
// leaves the rest for the next round
const maxOfferSkips = 5

// workerQualifies runs the account and KYC check for an offer (the pass is in the offer query)
func (s *InstantWorkServiceImpl) workerQualifies(ctx context.Context, workerID primitive.ObjectID, skill string) (bool, error) {
	if s.kyc == nil {
		return true, nil
	}
	u, err := s.userRepo.FindUserByID(ctx, workerID.Hex())
	if err != nil {
		return false, err
	}
	svc, err := s.repo.GetService(ctx, strings.ToLower(skill))
	if err != nil {
		return false, err
	}
	if svc == nil {
		svc = &InstantService{Code: strings.ToLower(skill)}
	}
	err = s.kycAllows(ctx, workerID, u, svc)
	if errors.Is(err, ErrVerificationRequired) {
		return false, nil
	}
	return err == nil, err
}
