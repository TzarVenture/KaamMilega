package instant_work

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"math"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/database"
	"km-backend/internal/features/notification"
	"km-backend/internal/features/payment"
	"km-backend/internal/features/promo"
	"km-backend/internal/features/user"
	"km-backend/internal/features/wallet"
	"km-backend/internal/storage"
	"km-backend/internal/maps"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

var (
	ErrPassRequired         = apperr.New("PASS_REQUIRED", "an active InstantPass (₹99) is required to go Free Now and receive dispatches")
	ErrPassQuotaExhausted   = apperr.New("PASS_QUOTA_EXHAUSTED", "your InstantPass has no kaam credits left. Buy a new pass to accept more kaam")
	ErrPassUsed             = apperr.New("PASS_USED", "this InstantPass has been used, so it can't be refunded")
	ErrPassRefundTooLate    = apperr.New("PASS_REFUND_WINDOW_CLOSED", "an InstantPass can only be refunded within 24 hours of buying it")
	ErrJobNotFound          = apperr.New("INSTANT_JOB_NOT_FOUND", "instant job not found")
	ErrUnauthorizedJob      = apperr.New("INSTANT_JOB_FORBIDDEN", "unauthorized access to this instant job")
	ErrJobNotCompleted      = apperr.New("INSTANT_JOB_NOT_COMPLETED", "this booking must be finished before it can be closed")
	ErrJobWrongState        = apperr.New("INSTANT_JOB_WRONG_STATE", "this can't be changed at its current stage")
	ErrSelfClaim            = apperr.New("INSTANT_JOB_SELF_CLAIM", "you can't accept a job you posted")
	ErrGigUnavailable       = apperr.New("GIG_UNAVAILABLE", "this kaam has already been taken by another worker or has expired")
	ErrClaimNotEligible     = apperr.New("INSTANT_CLAIM_NOT_ELIGIBLE", "this kaam is for another service or too far from you")
	ErrVerificationRequired = apperr.New("INSTANT_VERIFICATION_REQUIRED", "verify your account (KYC) before going online for kaam")
	ErrAlreadyOnGig         = apperr.New("INSTANT_ALREADY_ON_GIG", "finish your current kaam before taking another one")
	ErrOpenJobExists        = apperr.New("INSTANT_OPEN_JOB_EXISTS", "you already have an open spot job. Close or cancel it first")
	ErrInvalidLocation      = apperr.New("INSTANT_LOCATION_INVALID", "share a valid location")
	ErrSkillRequired        = apperr.New("INSTANT_SKILL_REQUIRED", "choose a skill")
)

// Limits on what a hirer or worker can enter
const (
	maxPayRate         = 1_00_000.0
	maxHourlyRate      = 10_000.0
	maxDurationHours   = 24
	maxSkillLength     = 60
	maxAddressLength   = 300
	maxNotesLength     = 1000
	defaultRadiusKm    = 5.0
	maxRadiusKm        = 10.0
	radarCandidatesMax = 30
)

func invalid(message string) error { return apperr.New("INSTANT_JOB_INVALID", message) }

type InstantWorkService interface {
	GetCandidateStatus(ctx context.Context, userID primitive.ObjectID) (*CandidateStatusResponse, error)
	ToggleAvailability(ctx context.Context, userID primitive.ObjectID, req ToggleAvailabilityRequest) (*InstantWorker, error)
	UpdateLocation(ctx context.Context, userID primitive.ObjectID, req LocationPingRequest) error
	GetNearbyCandidatesForRecruiter(ctx context.Context, lng, lat float64, radiusKm float64, skill string) ([]NearbyCandidateResult, error)

	PurchasePassWithWallet(ctx context.Context, userID primitive.ObjectID, couponCode string) (*InstantPass, *wallet.WalletSummaryResponse, *promo.Receipt, error)
	CreatePassOrder(ctx context.Context, userID primitive.ObjectID, couponCode string) (*CreatePassOrderResponse, error)
	VerifyPassPayment(ctx context.Context, userID primitive.ObjectID, req VerifyPassPaymentRequest) (*InstantPass, error)
	RefundPass(ctx context.Context, userID primitive.ObjectID) (*PassRefundResponse, error)
	SendSOS(ctx context.Context, userID, jobID primitive.ObjectID, req SOSRequest) (*SOSResponse, error)
	RegisterLiveActivity(ctx context.Context, userID, jobID primitive.ObjectID, req LiveActivityTokenRequest) error
	ReportProblem(ctx context.Context, userID, jobID primitive.ObjectID, req ReportRequest) (*BookingReport, error)
	MyReports(ctx context.Context, userID primitive.ObjectID, before *primitive.ObjectID, limit int) (*ReportPage, error)

	CreateSpotJob(ctx context.Context, recruiterID primitive.ObjectID, req CreateInstantJobRequest) (*InstantJob, error)
	GetNearbyJobsForCandidate(ctx context.Context, candidateID primitive.ObjectID, lng, lat float64, radiusKm float64, skill string) ([]InstantJob, error)
	ClaimSpotGig(ctx context.Context, candidateID primitive.ObjectID, jobID primitive.ObjectID) (*InstantJob, error)
	GetActiveJobForCandidate(ctx context.Context, candidateID primitive.ObjectID) (*InstantJob, error)
	GetActiveJobForRecruiter(ctx context.Context, recruiterID primitive.ObjectID) (*InstantJob, error)
	RecruiterHistory(ctx context.Context, recruiterID primitive.ObjectID, before *primitive.ObjectID, limit int) (*HistoryPage, error)
	CandidateHistory(ctx context.Context, candidateID primitive.ObjectID, before *primitive.ObjectID, limit int) (*HistoryPage, error)
	GetJob(ctx context.Context, userID, jobID primitive.ObjectID) (*InstantJob, error)
	BookingReceipt(ctx context.Context, userID, jobID primitive.ObjectID) (*ReceiptFile, error)
	CompleteSpotJob(ctx context.Context, candidateID primitive.ObjectID, jobID primitive.ObjectID, code string) (*InstantJob, error)
	StartGig(ctx context.Context, candidateID, jobID primitive.ObjectID, code string) (*InstantJob, error)
	MarkArrived(ctx context.Context, candidateID, jobID primitive.ObjectID, gps *ArrivalGPS) (*InstantJob, error)
	ConfirmCash(ctx context.Context, candidateID, jobID primitive.ObjectID, received bool) (*InstantJob, error)
	WithdrawJob(ctx context.Context, candidateID, jobID primitive.ObjectID) (*InstantJob, error)
	FinishSpotJob(ctx context.Context, recruiterID, jobID primitive.ObjectID) (*InstantJob, error)
	RateGig(ctx context.Context, recruiterID, jobID primitive.ObjectID, rating int, comment string) (*InstantJob, error)
	BookAgain(ctx context.Context, recruiterID, oldJobID primitive.ObjectID) (*InstantJob, error)
	CandidateRatings(ctx context.Context, candidateID primitive.ObjectID, before *primitive.ObjectID, limit int) (*RatingsPage, error)
	ListServices(ctx context.Context) ([]InstantService, error)
	CheckArea(ctx context.Context, lat, lng *float64) (*AreaCheck, error)
	AllServiceAreas(ctx context.Context) ([]AdminServiceArea, error)
	UpdateServiceArea(ctx context.Context, code string, ch ServiceAreaChange) (before, after *AdminServiceArea, err error)
	CloseSpotJob(ctx context.Context, recruiterID primitive.ObjectID, jobID primitive.ObjectID) (*InstantJob, error)
	CancelSpotJob(ctx context.Context, recruiterID primitive.ObjectID, jobID primitive.ObjectID) (*InstantJob, error)
	// One-at-a-time offers (offer_queue.go)
	DeclineOffer(ctx context.Context, workerID, jobID primitive.ObjectID) error
	AdvanceOffers(ctx context.Context) (int, error)
	ScheduledBookings(ctx context.Context, recruiterID primitive.ObjectID) ([]InstantJob, error)
	// Worker KYC: every reason the worker can't go online for a service (kyc.go)
	WorkerEligibility(ctx context.Context, userID primitive.ObjectID, skill string) (*Eligibility, error)
	// Bookings for several workers (group.go)
	GetGroup(ctx context.Context, recruiterID, groupID primitive.ObjectID) (*BookingGroup, error)
	CancelGroup(ctx context.Context, recruiterID, groupID primitive.ObjectID) (*BookingGroup, error)
	// Proof of work: photos at the address and the booking timeline (photos.go, timeline.go)
	AddJobPhoto(ctx context.Context, workerID, jobID primitive.ObjectID, in PhotoUpload) (*JobPhoto, error)
	ListJobPhotos(ctx context.Context, userID, jobID primitive.ObjectID) ([]JobPhoto, error)
	DeleteJobPhoto(ctx context.Context, workerID, jobID, photoID primitive.ObjectID) error
	SendPhotoPushes(ctx context.Context) (int, error)
	SweepOldPhotos(ctx context.Context) (int, error)
	JobTimeline(ctx context.Context, userID, jobID primitive.ObjectID) ([]TimelineEvent, error)
	GroupTimeline(ctx context.Context, recruiterID, groupID primitive.ObjectID) ([]TimelineEvent, error)
}

type InstantWorkServiceImpl struct {
	repo          InstantWorkRepository
	userRepo      user.UserRepository
	walletService wallet.WalletService
	notifService  notification.NotificationService
	cfg           *config.Config
	payments      payment.Service
	tx            database.Transactor
	promo         promo.Service
	maps          maps.Service
	etas          jobEtas
	near          ttlCache[nearKey, bool] // worker already close to the booking: the tracker stays "arriving" (push_flow.go)
	radarEtas     radarEtas
	cards         ttlCache[cardKey, *WorkerProfile] // worker card per job, workerCardTTL
	mailer        supportMailer                     // SOS and booking-report emails to support (safety.go)
	store         storage.Storage                   // booking photos, private bucket (photos.go)
	liveOut       func(notification.LiveUpdate)     // the hirer's live tracker (push_flow.go)
	kyc           *KYCService                       // worker KYC and eligibility (kyc.go), set by InstallKYC
}

func NewInstantWorkService(
	repo InstantWorkRepository,
	userRepo user.UserRepository,
	walletService wallet.WalletService,
	cfg *config.Config,
	notifService notification.NotificationService,
	payments payment.Service,
	tx database.Transactor,
	promoService promo.Service,
	mapsService maps.Service,
	mailer notification.Mailer,
	store storage.Storage,
) InstantWorkService {
	s := &InstantWorkServiceImpl{
		repo:          repo,
		userRepo:      userRepo,
		walletService: walletService,
		notifService:  notifService,
		liveOut:       notification.DispatchLive,
		cfg:           cfg,
		payments:      payments,
		tx:            tx,
		promo:         promoService,
		maps:          mapsService,
		mailer:        mailer,
		store:         store,
	}
	promoService.RegisterPricer(payment.PurposeInstantPass, func(context.Context, string, string) (int64, error) {
		return PassPricePaise, nil
	})
	payments.Register(payment.PurposeInstantPass, payment.Handlers{
		Fulfill: s.fulfillPass,
		Revoke:  s.revokePass,
	})
	walletService.RegisterPurchaseRevoker(wallet.CategoryPassPurchase, s.revokeWalletPass)
	return s
}

// displayName is the user's full name, or fallback
func displayName(u *user.User, fallback string) string {
	if u == nil {
		return fallback
	}
	if n := strings.TrimSpace(u.Name); n != "" {
		return n
	}
	if n := strings.TrimSpace(u.FirstName + " " + u.LastName); n != "" {
		return n
	}
	return fallback
}

// shortName turns "Ramesh Kumar" into "Ramesh K." for people who haven't been matched yet
func shortName(name string) string {
	parts := strings.Fields(name)
	if len(parts) < 2 {
		return name
	}
	last, _ := utf8.DecodeRuneInString(parts[len(parts)-1])
	return parts[0] + " " + string(last) + "."
}

func validLocation(lat, lng float64) bool {
	if math.IsNaN(lat) || math.IsNaN(lng) || lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		return false
	}
	return !(lat == 0 && lng == 0) // 0,0 is a missing location, not a real one
}

// radiusOrDefault keeps a search radius between 1 and 10 km
func radiusOrDefault(km float64) float64 {
	if math.IsNaN(km) || km <= 0 {
		return defaultRadiusKm
	}
	return math.Min(math.Max(km, 1), maxRadiusKm)
}

func (s *InstantWorkServiceImpl) notify(req notification.CreateNotificationRequest) {
	if s.notifService == nil {
		return
	}
	go func() { _, _ = s.notifService.CreateNotification(context.Background(), req) }()
}

// GetCandidateStatus returns availability, skill, and pass credits and expiry
func (s *InstantWorkServiceImpl) GetCandidateStatus(ctx context.Context, userID primitive.ObjectID) (*CandidateStatusResponse, error) {
	worker, err := s.repo.GetWorkerByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	pass, err := s.repo.GetActivePassByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	resp := &CandidateStatusResponse{CurrentLocation: GeoJSONPoint{Type: "Point", Coordinates: []float64{}}}
	if pass != nil {
		resp.HasActivePass = true
		resp.QuotaRemaining = pass.QuotaRemaining
		resp.QuotaTotal = pass.QuotaTotal
		resp.PassExpiresAt = &pass.ExpiresAt
		resp.PassRefundableUntil = passRefundableUntil(pass, time.Now())
		resp.PassRefundable = resp.PassRefundableUntil != nil
	}
	if worker != nil {
		resp.IsFreeNow = worker.IsFreeNow && pass != nil && pass.QuotaRemaining > 0
		resp.ActiveSkill = worker.ActiveSkill
		resp.HourlyRate = worker.HourlyRate
		if len(worker.Location.Coordinates) == 2 {
			resp.CurrentLocation = worker.Location
		}
		if !worker.LastPingAt.IsZero() {
			resp.LastPingAt = &worker.LastPingAt
		}
	}
	if resp.CurrentOffer, err = s.liveOfferFor(ctx, userID); err != nil {
		return nil, err
	}
	return resp, nil
}

// ToggleAvailability turns Free Now on (needs a pass with credits and a location) or off
func (s *InstantWorkServiceImpl) ToggleAvailability(ctx context.Context, userID primitive.ObjectID, req ToggleAvailabilityRequest) (*InstantWorker, error) {
	if !req.IsFreeNow {
		if err := s.repo.SetWorkerFreeNow(ctx, userID, false); err != nil {
			return nil, err
		}
		// A worker who stops being free passes on the booking offered to them, so the next
		// worker gets it now instead of after 60 seconds
		if offer, err := s.repo.LiveOfferForWorker(ctx, userID); err == nil && offer != nil {
			_ = s.DeclineOffer(ctx, userID, offer.ID)
		}
		worker, err := s.repo.GetWorkerByUserID(ctx, userID)
		if err != nil {
			return nil, err
		}
		if worker == nil {
			return &InstantWorker{UserID: userID}, nil
		}
		return worker, nil
	}

	svcRow, err := s.service(ctx, req.Skill)
	if err != nil {
		return nil, err
	}
	skill := svcRow.Code
	if math.IsNaN(req.HourlyRate) || req.HourlyRate < 0 || req.HourlyRate > maxHourlyRate {
		return nil, invalid(fmt.Sprintf("hourly rate must be between ₹0 and ₹%.0f", maxHourlyRate))
	}
	if !validLocation(req.Lat, req.Lng) {
		return nil, ErrInvalidLocation
	}

	pass, err := s.repo.GetActivePassByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if pass == nil {
		return nil, ErrPassRequired
	}
	if pass.QuotaRemaining <= 0 {
		return nil, ErrPassQuotaExhausted
	}
	if job, err := s.repo.GetActiveJobForCandidate(ctx, userID); err != nil {
		return nil, err
	} else if job != nil {
		return nil, ErrAlreadyOnGig
	}

	u, err := s.userRepo.FindUserByID(ctx, userID.Hex())
	if err != nil {
		return nil, err
	}
	// Workers go into people's homes: only an active account with the service's KYC level goes online
	if err := s.kycAllows(ctx, userID, u, svcRow); err != nil {
		return nil, err
	}
	worker := &InstantWorker{
		UserID:         userID,
		Name:           displayName(u, "Professional"),
		ActiveSkill:    skill,
		HourlyRate:     math.Round(req.HourlyRate*100) / 100,
		Location:       GeoJSONPoint{Type: "Point", Coordinates: []float64{req.Lng, req.Lat}},
		IsFreeNow:      true,
		QuotaRemaining: pass.QuotaRemaining,
		PassExpiresAt:  pass.ExpiresAt,
	}
	if u != nil {
		worker.Avatar = u.ProfileImage
		worker.Mobile = u.Mobile
	}
	return s.repo.SetWorkerAvailability(ctx, worker, true)
}

// UpdateLocation stores the worker's periodic location ping
func (s *InstantWorkServiceImpl) UpdateLocation(ctx context.Context, userID primitive.ObjectID, req LocationPingRequest) error {
	if !validLocation(req.Lat, req.Lng) {
		return ErrInvalidLocation
	}
	if err := s.repo.UpdateWorkerPing(ctx, userID, GeoJSONPoint{Type: "Point", Coordinates: []float64{req.Lng, req.Lat}}); err != nil {
		return err
	}
	// The hirer's tracker and "almost there" alert, without slowing the ping down
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		s.trackWorker(ctx, userID, req.Lat, req.Lng)
	}()
	return nil
}

// GetNearbyCandidatesForRecruiter lists free workers nearby. Locations are moved 100-180 m and
// names shortened, so nobody can be found exactly before they accept a job.
func (s *InstantWorkServiceImpl) GetNearbyCandidatesForRecruiter(ctx context.Context, lng, lat float64, radiusKm float64, skill string) ([]NearbyCandidateResult, error) {
	if !validLocation(lat, lng) {
		return nil, ErrInvalidLocation
	}
	candidates, err := s.repo.FindNearbyWorkers(ctx, lng, lat, radiusOrDefault(radiusKm)*1000, skill, radarCandidatesMax)
	if err != nil {
		return nil, err
	}
	// Drive times use the true locations, so they come before the locations are moved
	s.addRadarEtas(ctx, maps.LatLng{Lat: lat, Lng: lng}, candidates)
	for i := range candidates {
		candidates[i].Name = shortName(candidates[i].Name)
		if len(candidates[i].Location.Coordinates) == 2 {
			jLng, jLat := jitterCoordinates(candidates[i].Location.Coordinates[0], candidates[i].Location.Coordinates[1])
			candidates[i].Location.Coordinates = []float64{jLng, jLat}
			candidates[i].IsMasked = true
		}
	}
	return candidates, nil
}

// jitterCoordinates applies a 100-180m random privacy displacement
func jitterCoordinates(lng, lat float64) (float64, float64) {
	nBig, _ := rand.Int(rand.Reader, big.NewInt(80))
	distMeters := 100.0 + float64(nBig.Int64())

	angleBig, _ := rand.Int(rand.Reader, big.NewInt(360))
	angle := float64(angleBig.Int64()) * (math.Pi / 180.0)

	latRad := lat * (math.Pi / 180.0)
	cosLat := math.Cos(latRad)
	if cosLat < 0.0001 {
		cosLat = 1.0
	}

	dLat := (distMeters * math.Cos(angle)) / 111320.0
	dLng := (distMeters * math.Sin(angle)) / (111320.0 * cosLat)

	return lng + dLng, lat + dLat
}

// normaliseJob checks and tidies a spot job request
func normaliseJob(req CreateInstantJobRequest) (CreateInstantJobRequest, error) {
	req.Skill = strings.TrimSpace(req.Skill)
	req.Address = strings.TrimSpace(req.Address)
	req.Notes = strings.TrimSpace(req.Notes)
	req.RateType = strings.ToLower(strings.TrimSpace(req.RateType))

	switch {
	case req.Skill == "" || utf8.RuneCountInString(req.Skill) > maxSkillLength:
		return req, ErrSkillRequired
	case !validLocation(req.Lat, req.Lng):
		return req, ErrInvalidLocation
	case utf8.RuneCountInString(req.Address) < 3 || utf8.RuneCountInString(req.Address) > maxAddressLength:
		return req, invalid("enter the work address")
	case utf8.RuneCountInString(req.Notes) > maxNotesLength:
		return req, invalid(fmt.Sprintf("notes can be up to %d characters", maxNotesLength))
	case math.IsNaN(req.PayRate) || req.PayRate < 1 || req.PayRate > maxPayRate:
		return req, invalid(fmt.Sprintf("pay must be between ₹1 and ₹%.0f", maxPayRate))
	}
	if req.RateType == "" {
		req.RateType = "flat"
	}
	if req.RateType != "hourly" && req.RateType != "flat" {
		return req, invalid("rate type must be hourly or flat")
	}
	if req.DurationHours < 0 || req.DurationHours > maxDurationHours || (req.RateType == "hourly" && req.DurationHours < 1) {
		return req, invalid(fmt.Sprintf("duration must be between 1 and %d hours", maxDurationHours))
	}
	if req.RequiredWorkers == 0 {
		req.RequiredWorkers = 1
	}
	if req.RequiredWorkers != 1 {
		return req, invalid("one booking can have one worker for now")
	}
	req.PayRate = math.Round(req.PayRate*100) / 100
	req.RadiusKm = radiusOrDefault(req.RadiusKm)
	return req, nil
}

// CreateSpotJob posts a job and opens the 3-minute window for nearby workers to accept it
func (s *InstantWorkServiceImpl) CreateSpotJob(ctx context.Context, recruiterID primitive.ObjectID, req CreateInstantJobRequest) (*InstantJob, error) {
	return s.createJob(ctx, recruiterID, req, nil)
}

// createJob makes a booking and offers it to the first worker. preferred (Book again) is asked
// first when they are free and nearby: preferred[i] for the i-th worker's part of a booking for
// several workers.
func (s *InstantWorkServiceImpl) createJob(ctx context.Context, recruiterID primitive.ObjectID, req CreateInstantJobRequest, preferred []primitive.ObjectID) (*InstantJob, error) {
	workers, err := groupWorkers(req)
	if err != nil {
		return nil, err
	}
	method, err := paymentMethod(req.PaymentMethod)
	if err != nil {
		return nil, err
	}
	req.PaymentMethod = method
	req.PlaceID = strings.TrimSpace(req.PlaceID)
	req, err = s.placeForJob(ctx, req)
	if err != nil {
		return nil, err
	}
	// Only in the launch cities (checked before the wallet, so the hirer hears the real reason)
	if validLocation(req.Lat, req.Lng) {
		if err := s.requireServedArea(ctx, req.Lat, req.Lng); err != nil {
			return nil, err
		}
	}
	// The rate card sets the price, whatever the app sent
	if req, err = s.priceJob(ctx, recruiterID, req); err != nil {
		return nil, err
	}
	req, err = normaliseJob(req)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if req.ScheduledAt != nil {
		// A booking for later waits beside whatever the hirer books now, 3 at most
		if err := checkScheduleTime(*req.ScheduledAt, now); err != nil {
			return nil, err
		}
		if n, err := s.repo.CountScheduledJobs(ctx, recruiterID); err != nil {
			return nil, err
		} else if n >= maxScheduled {
			return nil, ErrTooManyScheduled
		}
	} else {
		open, err := s.openJobForRecruiter(ctx, recruiterID)
		if err != nil {
			return nil, err
		}
		if open != nil {
			return nil, ErrOpenJobExists
		}
	}

	u, err := s.userRepo.FindUserByID(ctx, recruiterID.Hex())
	if err != nil {
		return nil, err
	}
	companyName := ""
	recruiterMobile := ""
	if u != nil {
		companyName = strings.TrimSpace(u.CompanyName)
		recruiterMobile = u.Mobile
	}

	job := &InstantJob{
		RecruiterID:       recruiterID,
		RecruiterName:     displayName(u, "Hirer"),
		RecruiterMobile:   recruiterMobile,
		CompanyName:       companyName,
		Skill:             req.Skill,
		Location:          GeoJSONPoint{Type: "Point", Coordinates: []float64{req.Lng, req.Lat}},
		Address:           req.Address,
		PayRate:           req.PayRate,
		RateType:          req.RateType,
		DurationHours:     req.DurationHours,
		RequiredWorkers:   req.RequiredWorkers,
		Notes:             req.Notes,
		Status:            JobStatusDispatching,
		ExpiresAt:         now.Add(bookingWindow),
		OfferMode:         offerModeQueue,
		SearchRadiusM:     int(radiusOrDefault(req.RadiusKm) * 1000),
		PreferredWorkerID: preferredAt(preferred, 0),
		PaymentMethod:     method,
	}
	if req.ScheduledAt != nil {
		at := req.ScheduledAt.UTC()
		job.Status, job.ScheduledAt, job.ExpiresAt = JobStatusScheduled, &at, at
	}
	if workers > 1 {
		return s.createGroup(ctx, job, workers, preferred)
	}
	if err := s.repo.CreateJob(ctx, job); err != nil {
		return nil, err
	}
	if job.Status == JobStatusScheduled {
		return job, nil // the background worker starts its search scheduleLead before its time
	}
	// Offer it to the first worker now; if this fails, the background worker does it within seconds
	if err := s.offerNext(ctx, job.ID); err != nil {
		log.Printf("instant work: first offer for %s: %v", job.ID.Hex(), err)
	}
	if fresh, err := s.repo.GetJobByID(ctx, job.ID); err == nil && fresh != nil {
		return fresh, nil
	}
	return job, nil
}

// createGroup makes a booking for several workers: the group and one part like base per worker,
// all or nothing, then offers each part to its first worker. It answers with the first part and the
// whole group on it.
func (s *InstantWorkServiceImpl) createGroup(ctx context.Context, base *InstantJob, workers int, preferred []primitive.ObjectID) (*InstantJob, error) {
	g := &BookingGroup{RecruiterID: base.RecruiterID, WorkersWanted: workers}
	parts := make([]*InstantJob, workers)
	err := s.tx.Run(ctx, func(ctx context.Context) error {
		if err := s.repo.CreateGroup(ctx, g); err != nil {
			return err
		}
		for i := range parts {
			part := *base
			part.ID = primitive.NewObjectID()
			part.GroupID = &g.ID
			part.PreferredWorkerID = preferredAt(preferred, i)
			parts[i] = &part
			if err := s.repo.CreateJob(ctx, &part); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if base.Status != JobStatusScheduled {
		for _, part := range parts {
			if err := s.offerNext(ctx, part.ID); err != nil {
				log.Printf("instant work: first offer for %s: %v", part.ID.Hex(), err)
			}
		}
	}
	first := parts[0]
	if fresh, err := s.repo.GetJobByID(ctx, first.ID); err == nil && fresh != nil {
		first = fresh
	}
	s.withGroup(ctx, first)
	return first, nil
}

// preferredAt is the worker asked first for part i, if any
func preferredAt(preferred []primitive.ObjectID, i int) *primitive.ObjectID {
	if i >= len(preferred) || preferred[i].IsZero() {
		return nil
	}
	id := preferred[i]
	return &id
}

// GetNearbyJobsForCandidate lists open jobs near the worker
func (s *InstantWorkServiceImpl) GetNearbyJobsForCandidate(ctx context.Context, candidateID primitive.ObjectID, lng, lat float64, radiusKm float64, skill string) ([]InstantJob, error) {
	if !validLocation(lat, lng) {
		return nil, ErrInvalidLocation
	}
	return s.repo.FindNearbyJobsForWorker(ctx, lng, lat, radiusOrDefault(radiusKm)*1000, skill, candidateID)
}

// ClaimSpotGig gives the job to the worker and spends one credit, all or nothing. The credit
// update also serialises a worker's claims, so one credit can't win two gigs at once and a
// worker can't hold two gigs.
func (s *InstantWorkServiceImpl) ClaimSpotGig(ctx context.Context, candidateID primitive.ObjectID, jobID primitive.ObjectID) (*InstantJob, error) {
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, ErrJobNotFound
	}
	if job.RecruiterID == candidateID {
		return nil, ErrSelfClaim
	}
	// Only a worker offering this service, last seen inside the booking's search radius
	if fits, err := s.repo.WorkerFitsJob(ctx, job, candidateID); err != nil {
		return nil, err
	} else if !fits {
		return nil, ErrClaimNotEligible
	}

	u, err := s.userRepo.FindUserByID(ctx, candidateID.Hex())
	if err != nil {
		return nil, err
	}
	// The same account and KYC check as going online, for the booking's service
	svcRow, err := s.repo.GetService(ctx, strings.ToLower(job.Skill))
	if err != nil {
		return nil, err
	}
	if svcRow == nil {
		svcRow = &InstantService{Code: strings.ToLower(job.Skill)}
	}
	if err := s.kycAllows(ctx, candidateID, u, svcRow); err != nil {
		return nil, err
	}
	name := displayName(u, "Worker")
	mobile := ""
	if u != nil {
		mobile = u.Mobile
	}

	var claimed *InstantJob
	var freed []primitive.ObjectID // other places of the same booking that were waiting on this worker
	err = s.tx.Run(ctx, func(ctx context.Context) error {
		pass, err := s.repo.UseCredit(ctx, candidateID, job.CreditCost)
		if err != nil {
			return err
		}
		if active, err := s.repo.GetActiveJobForCandidate(ctx, candidateID); err != nil {
			return err
		} else if active != nil {
			return ErrAlreadyOnGig
		}
		if claimed, err = s.repo.ClaimJobAtomic(ctx, jobID, candidateID, name, mobile); err != nil {
			return err
		}
		if err := s.repo.CloseOffer(ctx, jobID, candidateID, "accepted"); err != nil {
			return err
		}
		if claimed.GroupID != nil {
			if freed, err = s.repo.DropSiblingOffers(ctx, *claimed.GroupID, candidateID); err != nil {
				return err
			}
		}
		if err := s.repo.SyncWorkerPass(ctx, candidateID, pass.QuotaRemaining, pass.ExpiresAt); err != nil {
			return err
		}
		return s.repo.SetWorkerFreeNow(ctx, candidateID, false)
	})
	if err != nil {
		return nil, err
	}
	for _, id := range freed {
		if err := s.offerNext(ctx, id); err != nil {
			log.Printf("instant work: offering %s after its worker took another place: %v", id.Hex(), err)
		}
	}

	go s.afterClaim(*claimed, candidateID, name)
	return claimed, nil
}

func (s *InstantWorkServiceImpl) GetActiveJobForCandidate(ctx context.Context, candidateID primitive.ObjectID) (*InstantJob, error) {
	job, err := s.repo.GetActiveJobForCandidate(ctx, candidateID)
	if err != nil {
		return nil, err
	}
	s.addWorkerTravel(ctx, job, false)
	return job, nil
}

// GetActiveJobForRecruiter returns the hirer's open job, with the worker's ETA, road line and
// position while they are on the way
func (s *InstantWorkServiceImpl) GetActiveJobForRecruiter(ctx context.Context, recruiterID primitive.ObjectID) (*InstantJob, error) {
	job, err := s.openJobForRecruiter(ctx, recruiterID)
	if err != nil {
		return nil, err
	}
	s.addHirerExtras(ctx, job)
	s.withGroup(ctx, job)
	return job, nil
}

// openJobForRecruiter is the hirer's open job, after expiring any nobody accepted
func (s *InstantWorkServiceImpl) openJobForRecruiter(ctx context.Context, recruiterID primitive.ObjectID) (*InstantJob, error) {
	if err := s.expireStale(ctx, recruiterID); err != nil {
		return nil, err
	}
	return s.repo.GetActiveJobForRecruiter(ctx, recruiterID)
}

// CancelSpotJob is the hirer calling off a booking: free while finding a worker, and after a worker
// accepts (before the start code) with the fee in cancel_fee.go
func (s *InstantWorkServiceImpl) CancelSpotJob(ctx context.Context, recruiterID primitive.ObjectID, jobID primitive.ObjectID) (*InstantJob, error) {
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
	if job.Status == JobStatusAccepted {
		return s.cancelAccepted(ctx, job)
	}
	cancelled, err := s.repo.CancelJob(ctx, jobID, recruiterID)
	// The worker whose phone is ringing with this booking hears it's off
	if err == nil && job.OfferedTo != nil && job.OfferExpiresAt != nil && time.Now().Before(*job.OfferExpiresAt) {
		s.notifyOfferWithdrawn(ctx, job, *job.OfferedTo)
	}
	return cancelled, err
}

// requireJob checks the job exists and that allowed says the caller may act on it
func (s *InstantWorkServiceImpl) requireJob(ctx context.Context, jobID primitive.ObjectID, allowed func(*InstantJob) bool) error {
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return err
	}
	if job == nil {
		return ErrJobNotFound
	}
	if !allowed(job) {
		return ErrUnauthorizedJob
	}
	return nil
}
