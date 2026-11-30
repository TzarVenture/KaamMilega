package application

import (
	"context"
	"time"

	"km-backend/internal/features/job"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// What a job seeker sees of their own applications. The employer's private review
// (rating, note) is never part of it.

// MyApplication is one of the candidate's applications
type MyApplication struct {
	ID          string    `json:"id"`
	JobID       string    `json:"job_id"`
	RecruiterID string    `json:"recruiter_id"`
	Status      string    `json:"status"`
	CoverLetter string    `json:"cover_letter"`
	ResumeURL   string    `json:"resume_url"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	// Timeline is every stage the application reached, oldest first, starting with Applied
	Timeline    []StageEvent `json:"timeline"`
	CanWithdraw bool         `json:"can_withdraw"`
	Job         *MyJobInfo   `json:"job,omitempty"`
}

// MyJobInfo is the job an application was for, as the candidate sees it
type MyJobInfo struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	Company          string `json:"company"`
	CompanyLogo      string `json:"company_logo,omitempty"`
	EmployerVerified bool   `json:"employer_verified"`
	Location         string `json:"location"`
	CityName         string `json:"city_name"`
	SalaryMin        int    `json:"salary_min"`
	SalaryMax        int    `json:"salary_max"`
	JobType          string `json:"job_type"`
	// What the job asks for, so the candidate can see how well they match
	Education     string    `json:"education,omitempty"`
	Gender        string    `json:"gender,omitempty"`
	ExperienceMin int       `json:"experience_min"`
	ExperienceMax int       `json:"experience_max"`
	Requirements  []string  `json:"requirements,omitempty"`
	PostedAt      time.Time `json:"posted_at"`
	// Open is false once the job is paused, closed or removed
	Open bool `json:"open"`
}

// ApplyState is what the job page needs to know about the candidate's application, if any
type ApplyState struct {
	Applied       bool       `json:"applied"`
	ApplicationID string     `json:"application_id,omitempty"`
	Status        string     `json:"status,omitempty"`
	CanWithdraw   bool       `json:"can_withdraw"`
	AppliedAt     *time.Time `json:"applied_at,omitempty"`
}

// jobIsOpen reports whether a job is taking applications
func jobIsOpen(j *job.Job) bool {
	return j != nil && !j.HiddenByAccount && job.CanonicalStatus(j.Status) == job.StatusOpen
}

// timeline turns the stored history into the stages shown to the candidate
func timeline(app *Application) []StageEvent {
	out := []StageEvent{{Status: "Applied", At: app.CreatedAt}}
	for _, ev := range app.History {
		st := knownStatus(ev.Status)
		if st == "" || st == "Applied" {
			continue
		}
		out = append(out, StageEvent{Status: st, At: ev.At})
	}
	// Older applications were moved before history was kept
	if cur := knownStatus(app.Status); cur != "" && cur != out[len(out)-1].Status {
		out = append(out, StageEvent{Status: cur, At: app.UpdatedAt})
	}
	return out
}

func toMine(app *Application, j *job.Job, emp map[primitive.ObjectID]job.Employer) MyApplication {
	status := knownStatus(app.Status)
	if status == "" {
		status = "Applied"
	}
	m := MyApplication{
		ID:          app.ID.Hex(),
		JobID:       app.JobID.Hex(),
		RecruiterID: app.RecruiterID.Hex(),
		Status:      status,
		CoverLetter: app.CoverLetter,
		ResumeURL:   app.ResumeURL,
		CreatedAt:   app.CreatedAt,
		UpdatedAt:   app.UpdatedAt,
		Timeline:    timeline(app),
		CanWithdraw: CanWithdraw(app.Status),
	}
	if j != nil && j.Status != "Deleted" {
		info := &MyJobInfo{
			ID: j.ID.Hex(), Title: j.Title, Company: j.Company,
			Location: j.Location, CityName: j.CityName,
			SalaryMin: j.SalaryMin, SalaryMax: j.SalaryMax, JobType: j.JobType,
			Education: j.Education, Gender: j.Gender, ExperienceMin: j.ExperienceMin, ExperienceMax: j.ExperienceMax,
			Requirements: j.Requirements, PostedAt: j.CreatedAt,
			Open: jobIsOpen(j),
		}
		if e, ok := emp[j.RecruiterID]; ok {
			info.EmployerVerified, info.CompanyLogo = e.Verified, e.Logo
		}
		m.Job = info
	}
	return m
}

// MyApplications lists the candidate's applications, newest first
func (s *ApplicationService) MyApplications(ctx context.Context, candidateID string) ([]MyApplication, error) {
	apps, err := s.repo.FindAll(ctx, ApplicationFilter{CandidateID: candidateID})
	if err != nil {
		return nil, err
	}
	jobs := map[primitive.ObjectID]*job.Job{}
	var recruiters []primitive.ObjectID
	for _, a := range apps {
		if _, seen := jobs[a.JobID]; seen {
			continue
		}
		j, _ := s.jobRepo.FindByID(ctx, a.JobID.Hex())
		jobs[a.JobID] = j
		if j != nil && !j.RecruiterID.IsZero() {
			recruiters = append(recruiters, j.RecruiterID)
		}
	}
	emp := map[primitive.ObjectID]job.Employer{}
	if s.employers != nil && len(recruiters) > 0 {
		if found, err := s.employers.Employers(ctx, recruiters); err == nil {
			emp = found
		}
	}
	out := make([]MyApplication, 0, len(apps))
	for i := range apps {
		out = append(out, toMine(&apps[i], jobs[apps[i].JobID], emp))
	}
	return out, nil
}

// ApplyStateFor tells the job page whether, and how far, the candidate applied
func (s *ApplicationService) ApplyStateFor(ctx context.Context, candidateID, jobID string) (*ApplyState, error) {
	cOID, err := primitive.ObjectIDFromHex(candidateID)
	if err != nil {
		return nil, ErrInvalidCandidate
	}
	jOID, err := primitive.ObjectIDFromHex(jobID)
	if err != nil {
		return nil, ErrInvalidJobID
	}
	apps, err := s.repo.FindAll(ctx, ApplicationFilter{CandidateID: cOID.Hex(), JobID: jOID.Hex()})
	if err != nil {
		return nil, err
	}
	if len(apps) == 0 {
		return &ApplyState{}, nil
	}
	a := apps[0]
	status := knownStatus(a.Status)
	if status == "" {
		status = "Applied"
	}
	at := a.CreatedAt
	return &ApplyState{Applied: true, ApplicationID: a.ID.Hex(), Status: status, CanWithdraw: CanWithdraw(a.Status), AppliedAt: &at}, nil
}

// candidateOnly keeps the parts of an application a candidate may see (used after a withdraw)
func candidateOnly(app *Application) fiber.Map {
	return fiber.Map{
		"id":           app.ID.Hex(),
		"job_id":       app.JobID.Hex(),
		"status":       knownStatus(app.Status),
		"updated_at":   app.UpdatedAt,
		"timeline":     timeline(app),
		"can_withdraw": CanWithdraw(app.Status),
	}
}
