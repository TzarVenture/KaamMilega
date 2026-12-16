package job

import (
	"time"

	"km-backend/internal/features/city"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Job struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	RecruiterID primitive.ObjectID `bson:"recruiter_id,omitempty" json:"recruiter_id"`
	Title       string             `bson:"title" json:"title"`
	Description string             `bson:"description" json:"description"`
	Company     string             `bson:"company" json:"company"`
	CityID      primitive.ObjectID `bson:"city_id,omitempty" json:"city_id"`
	CityName    string             `bson:"city_name" json:"city_name"`
	Location    string             `bson:"location" json:"location"` // Specific address if needed
	// AreaID is the industrial area or sector in the city (optional); AreaName is its name
	AreaID   *primitive.ObjectID `bson:"area_id,omitempty" json:"area_id,omitempty"`
	AreaName string              `bson:"area_name,omitempty" json:"area_name,omitempty"`

	SalaryMin   int    `bson:"salary_min" json:"salary_min"`
	SalaryMax   int    `bson:"salary_max" json:"salary_max"`
	SalaryRange string `bson:"salary_range,omitempty" json:"salary_range,omitempty"` // Deprecated but kept for backward compat if needed, or removed. I'll remove it to force new usage.

	JobType string `bson:"job_type" json:"job_type"`
	Status  string `bson:"status" json:"status"`
	// HiddenByAccount is set while the recruiter account is deactivated or pending deletion
	HiddenByAccount bool     `bson:"hidden_by_account,omitempty" json:"-"`
	Requirements    []string `bson:"requirements" json:"requirements"`
	WeOffer         []string `bson:"we_offer" json:"we_offer"`

	Gender    string `bson:"gender,omitempty" json:"gender,omitempty"`
	Education string `bson:"education,omitempty" json:"education,omitempty"`

	ExperienceMin int    `bson:"experience_min" json:"experience_min"`
	ExperienceMax int    `bson:"experience_max" json:"experience_max"`
	Experience    string `bson:"experience,omitempty" json:"experience,omitempty"` // Deprecated

	CreatedAt      time.Time `bson:"created_at" json:"created_at"`
	UpdatedAt      time.Time `bson:"updated_at" json:"updated_at"`
	ApplicantCount int       `bson:"-" json:"applicant_count"`
	// Applicants per pipeline stage, filled for the employer's own views
	StageCounts map[string]int `bson:"-" json:"stage_counts,omitempty"`
	// How many people opened the job (each once a day); only the employer sees it, as Views
	ViewCount int64     `bson:"view_count,omitempty" json:"-"`
	Views     *JobViews `bson:"-" json:"views,omitempty"`
	// Set when the employer was asked whether this long-open job is still hiring (jobstale)
	StaleRemindedAt *time.Time `bson:"stale_reminded_at,omitempty" json:"stale_reminded_at,omitempty"`
	// Set when the job was paused because nobody answered that reminder
	StalePausedAt *time.Time `bson:"stale_paused_at,omitempty" json:"stale_paused_at,omitempty"`

	// Filled from the recruiter's account when jobs are read, never stored on the job
	EmployerVerified bool   `bson:"-" json:"employer_verified"`
	CompanyLogo      string `bson:"-" json:"company_logo,omitempty"`
	// Open is true while the job takes applications (filled on public reads)
	Open bool `bson:"-" json:"open"`
}

type CreateJobRequest struct {
	Title         string   `json:"title" validate:"required"`
	Description   string   `json:"description" validate:"required"`
	Company       string   `json:"company" validate:"required"`
	CityID        string   `json:"city_id" validate:"required"`
	AreaID        string   `json:"area_id"`  // Optional area in the city
	Location      string   `json:"location"` // Optional specific address
	SalaryMin     int      `json:"salary_min"`
	SalaryMax     int      `json:"salary_max"`
	JobType       string   `json:"job_type" validate:"required"`
	Requirements  []string `json:"requirements"`
	WeOffer       []string `json:"we_offer"`
	Gender        string   `json:"gender"`
	Education     string   `json:"education"`
	ExperienceMin int      `json:"experience_min"`
	ExperienceMax int      `json:"experience_max"`
}

type UpdateJobRequest struct {
	Title         string   `json:"title"`
	Description   string   `json:"description"`
	Company       string   `json:"company"`
	CityID        string   `json:"city_id"`
	AreaID        *string  `json:"area_id"` // left out: kept; empty: cleared
	Location      string   `json:"location"`
	SalaryMin     *int     `json:"salary_min"` // Pointer to distinguish 0 from unset
	SalaryMax     *int     `json:"salary_max"`
	JobType       string   `json:"job_type"`
	Status        string   `json:"status"`
	Requirements  []string `json:"requirements"`
	WeOffer       []string `json:"we_offer"`
	Gender        *string  `json:"gender"`
	Education     *string  `json:"education"`
	ExperienceMin *int     `json:"experience_min"`
	ExperienceMax *int     `json:"experience_max"`
}

type JobFilter struct {
	Search  string   // Search inside Title, Description, Company
	CityIDs []string // Multi-select
	AreaIDs []string // Multi-select
	// NamedCities is what the names in CityIDs stand for, filled in by the service
	NamedCities map[string]city.NameMatch
	JobTypes    []string // Multi-select
	Genders     []string // Multi-select
	Education   []string // Multi-select

	// Range filters
	SalaryMin     *int
	SalaryMax     *int
	ExperienceMin *int
	ExperienceMax *int
	// Experience is the job seeker's own years: jobs whose range takes them in (no upper limit when max is 0)
	Experience *int
	// PostedWithinDays keeps jobs posted in the last N days
	PostedWithinDays int
	// IDs lists exactly these jobs (saved jobs), any status except removed and hidden
	IDs []string
	// Sort is "newest" (default) or "salary" (highest pay first)
	Sort string

	// RecruiterID lists one company's jobs (a company is its recruiter's account)
	RecruiterID string
	// Status keeps one status group: "open", "paused" or "closed" (any other value: all)
	Status string
	// PublicOnly leaves out paused and closed jobs (the public job search)
	PublicOnly bool

	Page  int
	Limit int
}
