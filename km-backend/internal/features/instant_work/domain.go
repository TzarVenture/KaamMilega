package instant_work

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// GeoJSONPoint represents a GeoJSON 2dsphere Point [longitude, latitude]
type GeoJSONPoint struct {
	Type        string    `bson:"type" json:"type"`               // Always "Point"
	Coordinates []float64 `bson:"coordinates" json:"coordinates"` // [Longitude, Latitude]
}

// JobStatus represents the state of a spot hiring job
type JobStatus string

const (
	JobStatusScheduled   JobStatus = "SCHEDULED"   // Booked for later; the search starts 30 minutes before scheduled_at (G8)
	JobStatusDispatching JobStatus = "DISPATCHING" // Broadcasted to nearby candidates, awaiting first claim
	JobStatusAccepted    JobStatus = "ACCEPTED"    // Claimed by a candidate via atomic CAS lock
	JobStatusInProgress  JobStatus = "IN_PROGRESS" // Worker is on-site / work initiated
	JobStatusCompleted   JobStatus = "COMPLETED"   // Finished, awaiting recruiter payment approval
	JobStatusClosed      JobStatus = "CLOSED"      // Approved & payment settled
	JobStatusCancelled   JobStatus = "CANCELLED"   // Cancelled before claim
	JobStatusExpired     JobStatus = "EXPIRED"     // Broadcast timed out with no candidates
)

// InstantWorker represents the live availability and positioning of a gig worker
type InstantWorker struct {
	ID             primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID         primitive.ObjectID `bson:"user_id" json:"user_id"`
	Name           string             `bson:"name" json:"name"`
	Avatar         string             `bson:"avatar" json:"avatar"`
	Mobile         string             `bson:"mobile" json:"mobile"`
	ActiveSkill    string             `bson:"active_skill" json:"active_skill"` // e.g. "driver", "electrician", "plumber"
	HourlyRate     float64            `bson:"hourly_rate" json:"hourly_rate"`
	Rating         float64            `bson:"rating" json:"rating"`         // e.g. 4.9
	TotalGigs      int                `bson:"total_gigs" json:"total_gigs"` // e.g. 24
	Location       GeoJSONPoint       `bson:"location" json:"location"`     // [lng, lat]
	IsFreeNow      bool               `bson:"is_free_now" json:"is_free_now"`
	LastPingAt     time.Time          `bson:"last_ping_at" json:"last_ping_at"`
	QuotaRemaining int                `bson:"quota_remaining" json:"quota_remaining"`
	PassExpiresAt  time.Time          `bson:"pass_expires_at" json:"pass_expires_at"` // copied from the pass, so the radar can skip expired ones
	UpdatedAt      time.Time          `bson:"updated_at" json:"updated_at"`
}

// Pass channels: how the pass was paid for
const (
	PassChannelWallet = "wallet"
	PassChannelOnline = "online"
)

// InstantPass is the ₹99 pass. It gives 10 gig credits and unlocks unlimited chats and the
// Expert application for 90 days. Running out of credits doesn't end the 90 days.
//
// HasActivePass means this is the user's current pass: true until the pass is refunded or
// replaced by a new one. A user has at most one such pass (unique partial index). Whether it's
// still valid also depends on ExpiresAt.
type InstantPass struct {
	ID                primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID            primitive.ObjectID `bson:"user_id" json:"user_id"`
	HasActivePass     bool               `bson:"has_active_pass" json:"has_active_pass"`
	Channel           string             `bson:"channel,omitempty" json:"channel,omitempty"`
	EndedReason       string             `bson:"ended_reason,omitempty" json:"ended_reason,omitempty"` // replaced or refunded
	QuotaTotal        int                `bson:"quota_total" json:"quota_total"`                       // 10
	QuotaRemaining    int                `bson:"quota_remaining" json:"quota_remaining"`               // decrements on accepted claim
	PriceINR          float64            `bson:"price_inr" json:"price_inr"`                           // 99.00
	RazorpayOrderID   string             `bson:"razorpay_order_id,omitempty" json:"razorpay_order_id,omitempty"`
	RazorpayPaymentID string             `bson:"razorpay_payment_id,omitempty" json:"razorpay_payment_id,omitempty"`
	BenefitUsedAt     *time.Time         `bson:"-" json:"-"` // first chat the pass paid for; blocks a refund
	ActivatedAt       time.Time          `bson:"activated_at" json:"activated_at"`
	ExpiresAt         time.Time          `bson:"expires_at" json:"expires_at"` // 90-day validity
	CreatedAt         time.Time          `bson:"created_at" json:"created_at"`
	UpdatedAt         time.Time          `bson:"updated_at" json:"updated_at"`
}

// InstantJob represents an on-demand spot hiring demand posted by a recruiter
type InstantJob struct {
	ID              primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	RecruiterID     primitive.ObjectID  `bson:"recruiter_id" json:"recruiter_id"`
	RecruiterName   string              `bson:"recruiter_name" json:"recruiter_name"`
	RecruiterMobile string              `bson:"recruiter_mobile,omitempty" json:"recruiter_mobile,omitempty"`
	CompanyName     string              `bson:"company_name" json:"company_name"`
	Skill           string              `bson:"skill" json:"skill"`
	Location        GeoJSONPoint        `bson:"location" json:"location"` // [lng, lat]
	Address         string              `bson:"address" json:"address"`
	PayRate         float64             `bson:"pay_rate" json:"pay_rate"`
	RateType        string              `bson:"rate_type" json:"rate_type"` // "hourly" or "flat"
	DurationHours   int                 `bson:"duration_hours" json:"duration_hours"`
	RequiredWorkers int                 `bson:"required_workers" json:"required_workers"`
	Notes           string              `bson:"notes" json:"notes"`
	Status          JobStatus           `bson:"status" json:"status"`
	CandidateID     *primitive.ObjectID `bson:"candidate_id,omitempty" json:"candidate_id,omitempty"`
	CandidateName   string              `bson:"candidate_name,omitempty" json:"candidate_name,omitempty"`
	CandidateMobile string              `bson:"candidate_mobile,omitempty" json:"candidate_mobile,omitempty"`
	MatchedAt       *time.Time          `bson:"matched_at,omitempty" json:"matched_at,omitempty"`
	CompletedAt     *time.Time          `bson:"completed_at,omitempty" json:"completed_at,omitempty"`
	ClosedAt        *time.Time          `bson:"closed_at,omitempty" json:"closed_at,omitempty"`
	CancelledAt     *time.Time          `bson:"cancelled_at,omitempty" json:"cancelled_at,omitempty"`
	ExpiresAt       time.Time           `bson:"expires_at" json:"expires_at"`    // the booking ends unaccepted at this time (8 minutes; a scheduled booking: its scheduled_at)
	ScheduledAt     *time.Time          `bson:"-" json:"scheduled_at,omitempty"` // the start time a booking for later was made for (G8)
	DistanceMeters  float64             `bson:"distance_meters,omitempty" json:"distance_meters,omitempty"`
	DistanceKm      float64             `bson:"-" json:"distance_km,omitempty"`
	WorkerEta       *TravelInfo         `bson:"-" json:"worker_eta,omitempty"`        // accepted job: the worker's drive time and road line (maps on)
	WorkerLocation  *WorkerLocation     `bson:"-" json:"worker_location,omitempty"`   // accepted job, hirer only: the worker's last fresh position
	WorkerProfile   *WorkerProfile      `bson:"-" json:"worker_profile,omitempty"`    // hirer only, once a worker accepted: photo, rating, badges
	CancelFee       float64             `bson:"-" json:"cancel_fee,omitempty"`        // hirer only, worker on the way: rupees cancelling costs after free_cancel_until
	FreeCancelUntil *time.Time          `bson:"-" json:"free_cancel_until,omitempty"` // hirer only, worker on the way: cancelling is free until then
	NoShowAt        *time.Time          `bson:"-" json:"no_show_at,omitempty"`        // hirer only, worker not arrived: from then cancelling is free again ("worker did not come")

	// One-at-a-time offers (offer_queue.go): "queue" while offered to one worker at a time,
	// "open" once any nearby free worker can accept
	OfferMode         string              `bson:"-" json:"offer_mode,omitempty"`
	OfferedTo         *primitive.ObjectID `bson:"-" json:"-"`
	OfferExpiresAt    *time.Time          `bson:"-" json:"offer_expires_at,omitempty"`    // the live offer's 60-second deadline
	PaymentMethod     string              `bson:"-" json:"payment_method"`                // wallet or cash (G7)
	CashStatus        string              `bson:"-" json:"cash_status,omitempty"`         // cash kaam, after the end: received or not_paid, as the worker said
	GroupID           *primitive.ObjectID `bson:"-" json:"group_id,omitempty"`            // set when this is one worker's part of a booking for 2-5 workers (G10)
	Group             *BookingGroup       `bson:"-" json:"group,omitempty"`               // the whole booking, on the hirer's views of a part
	CreditCost        int                 `bson:"-" json:"credit_cost"`                   // pass credits a worker spends to accept: 1, or 3 for cash
	PreferredWorkerID *primitive.ObjectID `bson:"-" json:"preferred_worker_id,omitempty"` // Book again (G9): offered this booking first
	OffersMade        int                 `bson:"-" json:"offers_made"`                   // workers offered so far, for the hirer's "finding a worker" screen
	SearchRadiusM     int                 `bson:"-" json:"-"`

	// The gig: codes the hirer gives the worker, billed time, payment and rating
	StartCode     string     `bson:"-" json:"-"` // never sent to the worker; the hirer sees it in Codes
	EndCode       string     `bson:"-" json:"-"`
	Codes         *JobCodes  `bson:"-" json:"codes,omitempty"`      // hirer's active job only
	ArrivedAt     *time.Time `bson:"-" json:"arrived_at,omitempty"` // worker tapped "I've arrived" (G11)
	Arrival       *ArrivalInfo `bson:"-" json:"arrival,omitempty"`     // where and when the worker arrived, and whether GPS confirmed it (C01)
	PhotoCount    *int         `bson:"-" json:"photo_count,omitempty"` // hirer only: photos the worker added at the address (C02)
	StartedAt     *time.Time `bson:"-" json:"started_at,omitempty"`
	EndedAt       *time.Time `bson:"-" json:"ended_at,omitempty"`
	BilledMinutes int        `bson:"-" json:"billed_minutes,omitempty"`
	Amount        float64    `bson:"-" json:"amount,omitempty"` // rupees billed for the gig
	AmountPaise   int64      `bson:"-" json:"-"`
	PaidAt        *time.Time `bson:"-" json:"paid_at,omitempty"`
	Rating        int        `bson:"-" json:"rating,omitempty"`
	RatingComment string     `bson:"-" json:"rating_comment,omitempty"`
	RatedAt       *time.Time `bson:"-" json:"rated_at,omitempty"`
	CreatedAt     time.Time  `bson:"created_at" json:"created_at"`
	UpdatedAt     time.Time  `bson:"updated_at" json:"updated_at"`
}

// NearbyCandidateResult represents a candidate pin returned from $geoNear aggregation
type NearbyCandidateResult struct {
	ID             primitive.ObjectID `bson:"_id" json:"id"`
	UserID         primitive.ObjectID `bson:"user_id" json:"user_id"`
	Name           string             `bson:"name" json:"name"`
	Avatar         string             `bson:"avatar" json:"avatar"`
	ActiveSkill    string             `bson:"active_skill" json:"active_skill"`
	HourlyRate     float64            `bson:"hourly_rate" json:"hourly_rate"`
	Rating         float64            `bson:"rating" json:"rating"`
	TotalGigs      int                `bson:"total_gigs" json:"total_gigs"`
	Location       GeoJSONPoint       `bson:"location" json:"location"`
	DistanceMeters float64            `bson:"distance_meters" json:"distance_meters"`
	DistanceKm     float64            `json:"distance_km"`
	IsMasked       bool               `json:"is_masked"`                  // If true, coordinates were jittered for privacy
	EtaMinutes     *int               `json:"eta_minutes,omitempty"`      // drive time by two-wheeler, closest workers only (maps on)
	RoadDistanceKm *float64           `json:"road_distance_km,omitempty"` // road distance, same workers
}

// --- DTO Request & Response Structures ---

type ToggleAvailabilityRequest struct {
	IsFreeNow  bool    `json:"is_free_now"`
	Skill      string  `json:"skill"`
	HourlyRate float64 `json:"hourly_rate"`
	Lat        float64 `json:"lat"`
	Lng        float64 `json:"lng"`
}

type LocationPingRequest struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

type CreateInstantJobRequest struct {
	Skill           string     `json:"skill"`
	Lat             float64    `json:"lat"`
	Lng             float64    `json:"lng"`
	Address         string     `json:"address"`
	RadiusKm        float64    `json:"radius_km"` // default 5.0 km
	PayRate         float64    `json:"pay_rate"`
	RateType        string     `json:"rate_type"` // "hourly" or "flat"
	DurationHours   int        `json:"duration_hours"`
	RequiredWorkers int        `json:"required_workers"` // workers per booking row: always 1 (a booking for more uses Workers)
	Workers         int        `json:"workers,omitempty"` // G10: how many workers for the same task, 1 to 5 (default 1)
	Notes           string     `json:"notes"`
	ScheduledAt     *time.Time `json:"scheduled_at,omitempty"`   // book for later (G8): a 30-minute start time, 8 am to 8 pm India time, 1 hour to 3 days ahead
	PaymentMethod   string     `json:"payment_method,omitempty"` // "wallet" (default) or "cash" (G7)
	// PlaceID is the address picked in the address search (/api/maps/autocomplete). When set
	// and maps are on, the server takes the pin from it; lat and lng are then only a fallback.
	PlaceID      string `json:"place_id,omitempty"`
	SessionToken string `json:"session_token,omitempty"` // the same token the address search used
	Language     string `json:"-"`                       // the request's language, for the place lookup
}

type ClaimGigRequest struct {
	JobID string `json:"job_id"`
}

// PassPurchaseRequest is the optional body of a pass purchase
type PassPurchaseRequest struct {
	CouponCode string `json:"coupon_code"`
}

type CreatePassOrderResponse struct {
	KeyID   string  `json:"key_id"`
	OrderID string  `json:"order_id"`
	Amount  float64 `json:"amount"` // 9900 paise
	PassINR float64 `json:"pass_inr"`
}

type VerifyPassPaymentRequest struct {
	RazorpayOrderID   string `json:"razorpay_order_id"`
	RazorpayPaymentID string `json:"razorpay_payment_id"`
	RazorpaySignature string `json:"razorpay_signature"`
}

type CandidateStatusResponse struct {
	IsFreeNow      bool       `json:"is_free_now"`
	ActiveSkill    string     `json:"active_skill"`
	HourlyRate     float64    `json:"hourly_rate"`
	QuotaRemaining int        `json:"quota_remaining"`
	HasActivePass  bool       `json:"has_active_pass"` // a pass that hasn't expired, even with 0 credits left
	QuotaTotal     int        `json:"quota_total"`
	PassExpiresAt  *time.Time `json:"pass_expires_at,omitempty"`
	// PassRefundable: show "Refund my pass" (POST /pass/refund) until pass_refundable_until
	PassRefundable      bool         `json:"pass_refundable"`
	PassRefundableUntil *time.Time   `json:"pass_refundable_until,omitempty"`
	CurrentLocation     GeoJSONPoint `json:"current_location"`
	LastPingAt          *time.Time   `json:"last_ping_at,omitempty"`
	// CurrentOffer is a booking offered to this worker alone, with offer_expires_at as the
	// deadline to accept (POST /claim) or decline (PUT /jobs/{id}/decline)
	CurrentOffer *InstantJob `json:"current_offer,omitempty"`
}
