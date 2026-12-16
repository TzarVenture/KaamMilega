package job

import (
	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type JobController struct {
	service *JobService
	config  *config.Config
	views   *ViewStore
}

func NewJobController(service *JobService, config *config.Config, views *ViewStore) *JobController {
	return &JobController{service: service, config: config, views: views}
}

func (c *JobController) CreateJob(ctx *fiber.Ctx) error {
	var req CreateJobRequest
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	userID, ok := ctx.Locals("user_id").(string)
	if !ok {
		return ctx.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	if _, err := primitive.ObjectIDFromHex(userID); err != nil {
		return ctx.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Invalid user ID format in token"})
	}
	recruiterID := userID

	job, err := c.service.CreateJob(ctx.Context(), &req, recruiterID)
	if err != nil {
		if apperr.CodeOf(err) == "PLAN_JOB_POSTS_USED_UP" {
			return ctx.Status(fiber.StatusPaymentRequired).JSON(apperr.Body(err))
		}
		return apperr.Respond(ctx, err)
	}

	return ctx.Status(fiber.StatusCreated).JSON(job)
}

func (c *JobController) GetJobs(ctx *fiber.Ctx) error {
	// recruiter_id lists one company's jobs under the same rules as the public list (paged,
	// deleted and hidden jobs left out, no applicant counts)
	recruiterID := ctx.Query("recruiter_id")
	if recruiterID != "" {
		if _, err := primitive.ObjectIDFromHex(recruiterID); err != nil {
			return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid recruiter ID format"})
		}
	}

	// Default filters
	page := ctx.QueryInt("page", 1)
	limit := ctx.QueryInt("limit", 10)

	// Helper functions
	getIntPtr := func(key string) *int {
		val := ctx.Query(key)
		if val == "" {
			return nil
		}
		if i, err := strconv.Atoi(val); err == nil {
			return &i
		}
		return nil
	}

	parseList := func(key string) []string {
		val := ctx.Query(key)
		if val == "" {
			return []string{}
		}
		return strings.Split(val, ",")
	}

	// Support both singular, plural, and city/cityName keys
	cityIDs := parseList("city_ids")
	if len(cityIDs) == 0 {
		cityIDs = parseList("city_id")
	}
	if len(cityIDs) == 0 && ctx.Query("city") != "" {
		cityIDs = append(cityIDs, ctx.Query("city"))
	}
	if len(cityIDs) == 0 && ctx.Query("cityName") != "" {
		cityIDs = append(cityIDs, ctx.Query("cityName"))
	}

	areaIDs := parseList("area_ids")
	if len(areaIDs) == 0 {
		areaIDs = parseList("area_id")
	}

	jobTypes := parseList("job_types")
	if len(jobTypes) == 0 {
		jobTypes = parseList("job_type")
	}

	// Support both singular and plural keys
	genders := parseList("genders")
	if len(genders) == 0 {
		genders = parseList("gender")
	}

	education := parseList("education") // education usually singular but support plural convention too if needed
	if len(education) == 0 {
		education = parseList("educations")
	}

	filter := JobFilter{
		Search:           ctx.Query("search"),
		CityIDs:          cityIDs,
		AreaIDs:          areaIDs,
		JobTypes:         jobTypes,
		Genders:          genders,
		Education:        education,
		SalaryMin:        getIntPtr("salary_min"),
		SalaryMax:        getIntPtr("salary_max"),
		ExperienceMin:    getIntPtr("experience_min"),
		ExperienceMax:    getIntPtr("experience_max"),
		Experience:       getIntPtr("experience"),
		PostedWithinDays: ctx.QueryInt("posted_within", 0),
		Sort:             ctx.Query("sort"),
		RecruiterID:      recruiterID,
		// Job seekers only see jobs taking applications; the admin list shows every job
		PublicOnly: !strings.HasPrefix(ctx.Path(), "/api/admin"),
		Page:       page,
		Limit:      limit,
	}

	jobs, total, err := c.service.GetAllJobs(ctx.Context(), filter)
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	return ctx.JSON(fiber.Map{
		"jobs":  jobs,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

func (c *JobController) GetMyJobs(ctx *fiber.Ctx) error {
	userID, ok := ctx.Locals("user_id").(string)
	if !ok {
		return ctx.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	if _, err := primitive.ObjectIDFromHex(userID); err != nil {
		return ctx.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Invalid user ID format in token", "received_id": userID})
	}

	jobs, err := c.service.GetJobsByRecruiter(ctx.Context(), userID)
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	return ctx.JSON(jobs)
}

func (c *JobController) GetJob(ctx *fiber.Ctx) error {
	id := ctx.Params("id")
	job, err := c.service.GetJob(ctx.Context(), id)
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	// Removed jobs and jobs of a deactivated account are gone for job seekers
	if job == nil || job.Status == "Deleted" || job.HiddenByAccount {
		return ctx.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Job not found"})
	}
	return ctx.JSON(job)
}

// GetJobsByIDs is GET /api/jobs/saved?ids=a,b,c: the job seeker's saved jobs, closed ones included
// so they can see a job stopped hiring (removed and hidden jobs are left out)
func (c *JobController) GetJobsByIDs(ctx *fiber.Ctx) error {
	ids := []string{}
	for _, id := range strings.Split(ctx.Query("ids"), ",") {
		if _, err := primitive.ObjectIDFromHex(strings.TrimSpace(id)); err == nil {
			ids = append(ids, strings.TrimSpace(id))
		}
	}
	if len(ids) == 0 {
		return ctx.JSON(fiber.Map{"jobs": []Job{}, "total": 0})
	}
	if len(ids) > maxSavedLookup {
		ids = ids[:maxSavedLookup]
	}
	jobs, total, err := c.service.GetAllJobs(ctx.Context(), JobFilter{IDs: ids})
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(fiber.Map{"jobs": jobs, "total": total})
}

// maxSavedLookup caps one saved-jobs request
const maxSavedLookup = 200

func (c *JobController) UpdateJob(ctx *fiber.Ctx) error {
	id := ctx.Params("id")
	var req UpdateJobRequest
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	userID, ok := ctx.Locals("user_id").(string)
	if !ok {
		return ctx.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	existingJob, err := c.service.GetJob(ctx.Context(), id)
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	if existingJob == nil || existingJob.Status == "Deleted" {
		return ctx.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Job not found"})
	}

	if existingJob.RecruiterID.Hex() != userID {
		return ctx.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "You rely don't own this job"})
	}

	// An employer may only open, pause or close a job (moderation statuses are the admin's)
	if req.Status != "" {
		if req.Status = CanonicalStatus(req.Status); req.Status == "" {
			return apperr.Respond(ctx, ErrInvalidJobStatus)
		}
	}

	// The company name follows the employer's profile; an edit can't rename it
	req.Company = ""

	job, err := c.service.UpdateJob(ctx.Context(), id, &req)
	if err != nil {
		return apperr.Respond(ctx, err)
	}
	return ctx.JSON(job)
}

func (c *JobController) DeleteJob(ctx *fiber.Ctx) error {
	id := ctx.Params("id")

	userID, ok := ctx.Locals("user_id").(string)
	if !ok {
		return ctx.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	existingJob, err := c.service.GetJob(ctx.Context(), id)
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	if existingJob == nil || existingJob.Status == "Deleted" {
		return ctx.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Job not found"})
	}

	if existingJob.RecruiterID.Hex() != userID {
		return ctx.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "You don't own this job"})
	}

	if err := c.service.DeleteJob(ctx.Context(), id); err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	return ctx.SendStatus(fiber.StatusNoContent)
}

func (c *JobController) AdminUpdateJobStatus(ctx *fiber.Ctx) error {
	id := ctx.Params("id")
	var req struct {
		Status string `json:"status"`
	}
	if err := ctx.BodyParser(&req); err != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	if req.Status == "" {
		return ctx.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Status is required"})
	}

	updateReq := UpdateJobRequest{
		Status: req.Status,
	}

	job, err := c.service.UpdateJob(ctx.Context(), id, &updateReq)
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	if job == nil {
		return ctx.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Job not found"})
	}

	return ctx.JSON(job)
}

func (c *JobController) AdminDeleteJob(ctx *fiber.Ctx) error {
	id := ctx.Params("id")
	if err := c.service.DeleteJob(ctx.Context(), id); err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(apperr.Body(err))
	}
	return ctx.SendStatus(fiber.StatusNoContent)
}
