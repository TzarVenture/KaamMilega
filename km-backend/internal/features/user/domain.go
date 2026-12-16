package user

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Roles
const (
	RoleAdmin     = "admin"
	RoleUser      = "user"
	RoleRecruiter = "recruiter"
	RoleExpert    = "expert"
)

// Account lifecycle states (internal/features/account). An empty value means active,
// so accounts created before the lifecycle existed need no migration.
const (
	AccountActive          = "active"
	AccountDeactivated     = "deactivated"
	AccountPendingDeletion = "pending_deletion"
	AccountDeleted         = "deleted"
	// AccountSuspended is set by an admin. It ends at suspended_until; no end date is a ban.
	AccountSuspended = "suspended"
)

// InactiveAccountStatuses are hidden from every listing, search and profile view
var InactiveAccountStatuses = []string{AccountDeactivated, AccountPendingDeletion, AccountDeleted, AccountSuspended}

// IsActiveAccount reports whether a stored account_status counts as active
func IsActiveAccount(status string) bool {
	return status == "" || status == AccountActive
}

type Document struct {
	Name string `bson:"name" json:"name"`
	URL  string `bson:"url" json:"url"`
}

// User represents the user model in MongoDB
type User struct {
	ID            primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Mobile        string             `bson:"mobile" json:"mobile"`
	Password      string             `bson:"password,omitempty" json:"-"`
	Roles         []string           `bson:"roles" json:"roles"`
	IsRegistered  bool               `bson:"is_registered" json:"is_registered"`
	OTPVerifiedAt *time.Time         `bson:"otp_verified_at,omitempty" json:"otp_verified_at"`
	CreatedAt     time.Time          `bson:"created_at" json:"created_at"`
	UpdatedAt     time.Time          `bson:"updated_at" json:"updated_at"`

	// Profile fields
	Name             string     `bson:"name,omitempty" json:"name,omitempty"`
	Username         string     `bson:"username,omitempty" json:"username,omitempty"`
	FirstName        string     `bson:"first_name,omitempty" json:"first_name,omitempty"`
	LastName         string     `bson:"last_name,omitempty" json:"last_name,omitempty"`
	Headline         string     `bson:"headline,omitempty" json:"headline,omitempty"`
	About            string     `bson:"about,omitempty" json:"about,omitempty"`
	AdditionalName   string     `bson:"additional_name,omitempty" json:"additional_name,omitempty"`
	Pronouns         string     `bson:"pronouns,omitempty" json:"pronouns,omitempty"`
	Address          string     `bson:"address,omitempty" json:"address,omitempty"`
	ProfileImage     string     `bson:"profile_image,omitempty" json:"profile_image,omitempty"`
	CoverImage       string     `bson:"cover_image,omitempty" json:"cover_image,omitempty"`
	Gender           string     `bson:"gender,omitempty" json:"gender,omitempty"`
	DateOfBirth      string     `bson:"date_of_birth,omitempty" json:"date_of_birth,omitempty"`
	MaritalStatus    string     `bson:"marital_status,omitempty" json:"marital_status,omitempty"`
	EducationLevel   string     `bson:"education_level,omitempty" json:"education_level,omitempty"`
	WorkExperience   string     `bson:"work_experience,omitempty" json:"work_experience,omitempty"`
	City             string     `bson:"city,omitempty" json:"city,omitempty"`
	State            string     `bson:"state,omitempty" json:"state,omitempty"`
	Country          string     `bson:"country,omitempty" json:"country,omitempty"`
	JobCategories    []string   `bson:"job_categories,omitempty" json:"job_categories,omitempty"`
	ExperienceDetail string     `bson:"experience_detail,omitempty" json:"experience_detail,omitempty"`
	Email            string     `bson:"email,omitempty" json:"email,omitempty"`
	IsEmailVerified  bool       `bson:"is_email_verified" json:"is_email_verified"`
	EmailVerifiedAt  *time.Time `bson:"email_verified_at,omitempty" json:"email_verified_at,omitempty"`
	IsConsultant     bool       `bson:"is_consultant,omitempty" json:"is_consultant,omitempty"`

	// PreferredAreas are the areas they want to work in (preferred_areas.go); only they see the list
	PreferredAreas []PreferredArea `bson:"preferred_areas,omitempty" json:"preferred_areas,omitempty"`

	// New Profile Fields
	Education         []Education                   `bson:"education,omitempty" json:"education,omitempty"`
	Experience        []Experience                  `bson:"experience,omitempty" json:"experience,omitempty"`
	Skills            []string                      `bson:"skills,omitempty" json:"skills,omitempty"`
	Projects          []Project                     `bson:"projects,omitempty" json:"projects,omitempty"`
	PortfolioURL      string                        `bson:"portfolio_url,omitempty" json:"portfolio_url,omitempty"`
	PortfolioLabel    string                        `bson:"portfolio_label,omitempty" json:"portfolio_label,omitempty"`
	BookmarkedJobs    []string                      `bson:"bookmarked_jobs,omitempty" json:"bookmarked_jobs,omitempty"`
	Settings          UserSettings                  `bson:"settings,omitempty" json:"settings,omitempty"`
	OpenToWork        *OpenToWorkPreferences        `bson:"open_to_work,omitempty" json:"open_to_work,omitempty"`
	ProvidingServices *ProvidingServicesPreferences `bson:"providing_services,omitempty" json:"providing_services,omitempty"`

	// Recruiter / Company specific fields
	CompanyName        string     `bson:"company_name,omitempty" json:"company_name,omitempty"`
	CompanyLogo        string     `bson:"company_logo,omitempty" json:"company_logo,omitempty"`
	CompanyWebsite     string     `bson:"company_website,omitempty" json:"company_website,omitempty"`
	CompanyCover       string     `bson:"company_cover,omitempty" json:"company_cover,omitempty"`
	CompanyAbout       string     `bson:"company_about,omitempty" json:"company_about,omitempty"`
	CompanyCity        string     `bson:"company_city,omitempty" json:"company_city,omitempty"` // where the company is based (City is the recruiter's own)
	CompanySize        string     `bson:"company_size,omitempty" json:"company_size,omitempty"` // one of CompanySizes
	GST                string     `bson:"gst,omitempty" json:"gst,omitempty"`
	CompanyDocuments   []Document `bson:"company_documents,omitempty" json:"company_documents,omitempty"`
	Industry           string     `bson:"industry,omitempty" json:"industry,omitempty"`
	VerificationStatus string     `bson:"verification_status,omitempty" json:"verification_status,omitempty"` // e.g. "verified", "pending", "rejected"
	LastActiveAt       time.Time  `bson:"last_active_at,omitempty" json:"last_active_at,omitempty"`
	LastLoginLat       float64    `bson:"last_login_lat,omitempty" json:"last_login_lat,omitempty"`
	LastLoginLng       float64    `bson:"last_login_lng,omitempty" json:"last_login_lng,omitempty"`
	// Expert Profile specific fields
	ExpertCategory       string     `bson:"expert_category,omitempty" json:"expert_category,omitempty"`
	ExpertBio            string     `bson:"expert_bio,omitempty" json:"expert_bio,omitempty"`
	ExpertPricing        float64    `bson:"expert_pricing,omitempty" json:"expert_pricing,omitempty"`
	ExpertDocuments      []Document `bson:"expert_documents,omitempty" json:"expert_documents,omitempty"`
	ExpertApprovalStatus string     `bson:"expert_approval_status,omitempty" json:"expert_approval_status,omitempty"`
	// Identity and payout details of the Expert application (masked; see ExpertKYC)
	ExpertKYC *ExpertKYC `bson:"expert_kyc,omitempty" json:"expert_kyc,omitempty"` // "pending", "approved", "rejected"

	// Badges (see badges.go). The police certificate is private; the rating summary is written
	// when a review comes in, so lists can show Top rated without reading every review.
	PoliceVerification *PoliceVerification `bson:"police_verification,omitempty" json:"police_verification,omitempty"`
	RatingAverage      float64             `bson:"rating_average,omitempty" json:"rating_average,omitempty"`
	RatingCount        int                 `bson:"rating_count,omitempty" json:"rating_count,omitempty"`
	// Expert auto-block (client answer Q59): set once 10 reviews of 2 stars or less came in since
	// the last lift. A held Expert is hidden from lists and can't be booked until an admin lifts it.
	ExpertHeldAt *time.Time `bson:"expert_held_at,omitempty" json:"expert_held_at,omitempty"`
	// ExpertLowReviewBase is how many low reviews the Expert had when the last hold was lifted
	ExpertLowReviewBase int `bson:"expert_low_review_base,omitempty" json:"-"`

	// Resume the member keeps on their profile (a private file). Never sent in profile
	// responses: the owner reads it from GET /user/resume, recruiters through a counted download.
	Resume *ProfileResume `bson:"resume,omitempty" json:"-"`
	// ResumeShared: the member lets recruiters download their resume. Only true while a resume is saved.
	ResumeShared bool `bson:"resume_shared,omitempty" json:"resume_shared,omitempty"`
	// Badges is computed for responses (never stored)
	Badges []string `bson:"-" json:"badges"`

	// Account lifecycle (see internal/features/account)
	AccountStatus        string     `bson:"account_status,omitempty" json:"account_status,omitempty"`
	DeactivatedAt        *time.Time `bson:"deactivated_at,omitempty" json:"deactivated_at,omitempty"`
	DeletionRequestedAt  *time.Time `bson:"deletion_requested_at,omitempty" json:"deletion_requested_at,omitempty"`
	DeletionScheduledFor *time.Time `bson:"deletion_scheduled_for,omitempty" json:"deletion_scheduled_for,omitempty"`
	DeletedAt            *time.Time `bson:"deleted_at,omitempty" json:"-"`
	// Set while an admin has suspended the account (account_status "suspended")
	SuspendedAt      *time.Time         `bson:"suspended_at,omitempty" json:"suspended_at,omitempty"`
	SuspendedUntil   *time.Time         `bson:"suspended_until,omitempty" json:"suspended_until,omitempty"` // nil = permanent ban
	SuspensionReason string             `bson:"suspension_reason,omitempty" json:"suspension_reason,omitempty"`
	SuspendedBy      primitive.ObjectID `bson:"suspended_by,omitempty" json:"-"`
	// SessionVersion is embedded in every login token; incrementing it signs the user out everywhere
	SessionVersion int `bson:"session_version,omitempty" json:"-"`
	// JobAlertsLastRunAt is written by the job-alert worker. It must be part of this struct:
	// UpdateUser replaces the whole document, so unknown fields would be erased on every save.
	JobAlertsLastRunAt *time.Time `bson:"job_alerts_last_run_at,omitempty" json:"-"`
	// HasPassword is computed for the owner's own profile response (never stored)
	HasPassword bool `bson:"-" json:"has_password"`
	// ConnectionsCount is counted live for profile responses (never stored)
	ConnectionsCount int64 `bson:"-" json:"connections_count"`
}

type Education struct {
	ID           string `bson:"id" json:"id"` // Unique ID for the entry
	SchoolName   string `bson:"school_name" json:"school_name"`
	Degree       string `bson:"degree" json:"degree"`
	FieldOfStudy string `bson:"field_of_study" json:"field_of_study"`
	StartDate    string `bson:"start_date" json:"start_date"` // e.g. "2020-09"
	EndDate      string `bson:"end_date" json:"end_date"`     // e.g. "2024-06" or empty
	Grade        string `bson:"grade" json:"grade"`
	Description  string `bson:"description" json:"description"`
}

type Experience struct {
	ID             string   `bson:"id" json:"id"` // Unique ID for the entry
	Title          string   `bson:"title" json:"title"`
	EmploymentType string   `bson:"employment_type" json:"employment_type"`
	CompanyName    string   `bson:"company_name" json:"company_name"`
	Location       string   `bson:"location" json:"location"`
	StartDate      string   `bson:"start_date" json:"start_date"`
	EndDate        string   `bson:"end_date" json:"end_date"`
	Description    string   `bson:"description" json:"description"`
	Skills         []string `bson:"skills" json:"skills"`
}

type Project struct {
	ID             string   `bson:"id" json:"id"`
	Title          string   `bson:"title" json:"title"`
	AssociatedWith string   `bson:"associated_with,omitempty" json:"associated_with,omitempty"`
	StartDate      string   `bson:"start_date,omitempty" json:"start_date,omitempty"`
	EndDate        string   `bson:"end_date,omitempty" json:"end_date,omitempty"`
	IsCurrent      bool     `bson:"is_current,omitempty" json:"is_current,omitempty"`
	ProjectURL     string   `bson:"project_url,omitempty" json:"project_url,omitempty"`
	Description    string   `bson:"description,omitempty" json:"description,omitempty"`
	Skills         []string `bson:"skills,omitempty" json:"skills,omitempty"`
}

// OTP represents an OTP entry
type OTP struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Mobile    string             `bson:"mobile,omitempty" json:"mobile,omitempty"`
	Email     string             `bson:"email,omitempty" json:"email,omitempty"`
	Code      string             `bson:"code" json:"code"`
	ExpiresAt time.Time          `bson:"expires_at" json:"expires_at"`
	Used      bool               `bson:"used" json:"used"`
	Attempts  int                `bson:"attempts" json:"-"`
	CreatedAt time.Time          `bson:"created_at" json:"created_at"`
}

// Requests/Responses

type SendOTPRequest struct {
	Mobile string `json:"mobile"`
	Role   string `json:"role"` // "user" or "recruiter"
}

type VerifyOTPRequest struct {
	Mobile string `json:"mobile"`
	Code   string `json:"code"`
	Role   string `json:"role"` // "user" or "recruiter"
}

type VerifyOTPResponse struct {
	Token        string `json:"token"`
	IsRegistered bool   `json:"is_registered"`
	User         *User  `json:"user"`
}

type RegisterRequest struct {
	Mobile           string     `json:"mobile"` // Should match token claim normally
	Roles            []string   `json:"roles"`
	Name             string     `json:"name"`
	Headline         string     `json:"headline"`
	Skills           []string   `json:"skills"`
	Gender           string     `json:"gender"`
	EducationLevel   string     `json:"education_level"`
	WorkExperience   string     `json:"work_experience"`
	City             string     `json:"city"`
	JobCategories    []string   `json:"job_categories"`
	ExperienceDetail string     `json:"experience_detail"`
	Email            string     `json:"email"`
	Password         string     `json:"password,omitempty"`
	IsEmailVerified  bool       `json:"is_email_verified"`
	IsConsultant     bool       `json:"is_consultant"`
	CompanyName      string     `json:"company_name,omitempty"`
	CompanyWebsite   string     `json:"company_website,omitempty"`
	CompanyLogo      string     `json:"company_logo,omitempty"`
	CompanyAbout     string     `json:"company_about,omitempty"`
	CompanyCity      string     `json:"company_city,omitempty"`
	CompanySize      string     `json:"company_size,omitempty"`
	GST              string     `json:"gst,omitempty"`
	Industry         string     `json:"industry,omitempty"`
	CompanyDocuments []Document `json:"company_documents,omitempty"`
}

type ProfileCompletion struct {
	Score            int                `json:"score"`
	Tier             int                `json:"tier"`
	TierName         string             `json:"tier_name"`
	MissingFields    []string           `json:"missing_fields"`
	UnlockedServices []string           `json:"unlocked_services"`
	Criteria         []ProfileCriterion `json:"criteria"`
	ExperienceYears  float64            `json:"experience_years"`
	ExpertEligible   bool               `json:"expert_eligible"`
}

type LoginResponse struct {
	Token string `json:"token"`
	User  *User  `json:"user"`
}

type SendEmailOTPRequest struct {
	Email string `json:"email"`
}

type VerifyEmailOTPRequest struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

type UserFilter struct {
	Role                 string
	Search               string
	CompanyName          string
	VerificationStatus   string
	ExpertApprovalStatus string
	Page                 int
	Limit                int
	// AdminView (admin endpoints only) also returns deactivated/deleted accounts and private
	// profiles, and lets Search match mobile and email. Public views never search contact details.
	AdminView bool
}

type PasswordLoginRequest struct {
	Email      string `json:"email"`
	Identifier string `json:"identifier,omitempty"` // Fallback for backwards compatibility
	Password   string `json:"password"`
	Role       string `json:"role,omitempty"`
}

type SetPasswordRequest struct {
	CurrentPassword string `json:"current_password,omitempty"`
	NewPassword     string `json:"new_password"`
}

type PasswordLoginResponse struct {
	Token                 string `json:"token,omitempty"`
	User                  *User  `json:"user,omitempty"`
	IsRegistered          bool   `json:"is_registered,omitempty"`
	RequiresPasswordSetup bool   `json:"requires_password_setup,omitempty"`
	Message               string `json:"message,omitempty"`
}

type ForgotPasswordRequest struct {
	Email string `json:"email"`
	Role  string `json:"role,omitempty"`
}

type ResetPasswordRequest struct {
	Email       string `json:"email"`
	Code        string `json:"code"`
	NewPassword string `json:"new_password"`
	Role        string `json:"role,omitempty"`
}

type UserSettings struct {
	EmailJobAlerts          bool   `bson:"email_job_alerts" json:"email_job_alerts"`
	EmailApplicationUpdates bool   `bson:"email_application_updates" json:"email_application_updates"`
	EmailMarketing          bool   `bson:"email_marketing" json:"email_marketing"`
	SMSAlerts               bool   `bson:"sms_alerts" json:"sms_alerts"`
	PushNotifications       bool   `bson:"push_notifications" json:"push_notifications"`
	ProfileVisibility       string `bson:"profile_visibility" json:"profile_visibility"` // "public", "connections", "private"
	Language                string `bson:"language" json:"language"`                     // "hi", "mr", "gu", "bn", "en" (km-frontend/src/i18n/config.ts)
	EnableAIRecommendations bool   `bson:"enable_ai_recommendations" json:"enable_ai_recommendations"`
	SearchEngineIndexing    bool   `bson:"search_engine_indexing" json:"search_engine_indexing"`
	// ProfileViewing is how the member appears when they view someone's profile: "name",
	// "characteristics" or "private" (analytics.ViewAsName and so on); empty means "name"
	ProfileViewing string `bson:"profile_viewing,omitempty" json:"profile_viewing"`
}

// DefaultUserSettings provides initial standard settings matching the frontend defaults
func DefaultUserSettings() UserSettings {
	return UserSettings{
		EmailJobAlerts:          true,
		EmailApplicationUpdates: true,
		EmailMarketing:          false,
		SMSAlerts:               true,
		PushNotifications:       true,
		ProfileVisibility:       "public",
		Language:                "en",
		EnableAIRecommendations: true,
		SearchEngineIndexing:    true,
		ProfileViewing:          "name",
	}
}

type UpdateUsernameRequest struct {
	Username string `json:"username" validate:"required"`
}

type OpenToWorkPreferences struct {
	IsOpen     bool     `bson:"is_open" json:"is_open"`
	JobTitles  []string `bson:"job_titles,omitempty" json:"job_titles,omitempty"`
	JobTypes   []string `bson:"job_types,omitempty" json:"job_types,omitempty"`
	Locations  []string `bson:"locations,omitempty" json:"locations,omitempty"`
	Visibility string   `bson:"visibility,omitempty" json:"visibility,omitempty"` // "all", "recruiters"
}

type ProvidingServicesPreferences struct {
	IsProviding bool     `bson:"is_providing" json:"is_providing"`
	Services    []string `bson:"services,omitempty" json:"services,omitempty"`
	HourlyRate  float64  `bson:"hourly_rate,omitempty" json:"hourly_rate,omitempty"`
	Currency    string   `bson:"currency,omitempty" json:"currency,omitempty"`
	Description string   `bson:"description,omitempty" json:"description,omitempty"`
}

type GlobalSearchResultItem struct {
	ID       string `json:"id"`
	Type     string `json:"type"`     // "user", "company", "job", "event"
	Title    string `json:"title"`    // Name or Title
	Subtitle string `json:"subtitle"` // Headline, Industry, or Location
	Badge    string `json:"badge"`    // "Candidate", "Recruiter", "Admin", "Active", etc.
	Avatar   string `json:"avatar,omitempty"`
	URL      string `json:"url"` // Deep link into admin portal page
}

type GlobalSearchResponse struct {
	Query     string                   `json:"query"`
	Total     int                      `json:"total"`
	Users     []GlobalSearchResultItem `json:"users"`
	Companies []GlobalSearchResultItem `json:"companies"`
	Jobs      []GlobalSearchResultItem `json:"jobs"`
	Events    []GlobalSearchResultItem `json:"events"`
}

// ProfileResume is the resume a member keeps on their profile (file kind "resume", private)
type ProfileResume struct {
	URL        string    `bson:"url" json:"url"`
	Name       string    `bson:"name" json:"name"`
	UploadedAt time.Time `bson:"uploaded_at" json:"uploaded_at"`
}
