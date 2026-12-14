package instant_work

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"km-backend/internal/common/apperr"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Proof of work (C01-C04) routes: photos at the booking's address and the booking's timeline

// proofStatus is the HTTP status for the photo errors; the rest go through fail
func proofStatus(err error) int {
	switch {
	case errors.Is(err, ErrPhotoNotFound):
		return fiber.StatusNotFound
	case errors.Is(err, ErrPhotoWindowClosed), errors.Is(err, ErrPhotoLimit), errors.Is(err, ErrPhotoDeleteTooLate):
		return fiber.StatusConflict
	case errors.Is(err, ErrPhotoTooBig):
		return fiber.StatusRequestEntityTooLarge
	case errors.Is(err, ErrPhotoType):
		return fiber.StatusUnsupportedMediaType
	case errors.Is(err, ErrPhotosUnavailable):
		return fiber.StatusServiceUnavailable
	}
	return 0
}

func failProof(c *fiber.Ctx, err error) error {
	if status := proofStatus(err); status != 0 {
		return c.Status(status).JSON(apperr.Body(err))
	}
	return fail(c, err)
}

// formFloat reads a number from a multipart field, nil when it is missing
func formFloat(c *fiber.Ctx, key string) (*float64, error) {
	raw := strings.TrimSpace(c.FormValue(key))
	if raw == "" {
		return nil, nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return nil, ErrInvalidLocation
	}
	return &v, nil
}

// AddJobPhoto godoc
// @Summary Add a photo taken at the booking's address (worker)
// @Description Multipart form: photo (JPEG or PNG file, up to 5 MB), lat, lng, taken_at (RFC 3339, optional). From the arrival until 1 hour after the kaam ends, up to 20 per booking, within 200 m of the booking's pin. The hirer gets one push per minute of uploads.
// @Tags Instant Work
// @Security BearerAuth
// @Accept multipart/form-data
// @Produce json
// @Param id path string true "Booking id"
// @Success 201 {object} JobPhoto
// @Failure 400 {object} map[string]string "INSTANT_PHOTO_LOCATION_REQUIRED, INSTANT_LOCATION_INVALID, INSTANT_PHOTO_TIME_INVALID"
// @Failure 404 {object} map[string]string "INSTANT_JOB_NOT_FOUND"
// @Failure 409 {object} map[string]string "INSTANT_PHOTO_WINDOW_CLOSED, INSTANT_PHOTO_LIMIT"
// @Failure 413 {object} map[string]string "INSTANT_PHOTO_TOO_BIG"
// @Failure 415 {object} map[string]string "INSTANT_PHOTO_TYPE"
// @Failure 422 {object} map[string]interface{} "INSTANT_TOO_FAR, with distance_m"
// @Router /api/instant-work/jobs/{id}/photos [post]
func (ctrl *InstantWorkController) AddJobPhoto(c *fiber.Ctx) error {
	workerID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	header, err := c.FormFile("photo")
	if err != nil {
		return failProof(c, ErrPhotoType)
	}
	if header.Size > maxPhotoBytes {
		return failProof(c, ErrPhotoTooBig)
	}
	in := PhotoUpload{}
	if in.Lat, err = formFloat(c, "lat"); err != nil {
		return fail(c, err)
	}
	if in.Lng, err = formFloat(c, "lng"); err != nil {
		return fail(c, err)
	}
	if raw := strings.TrimSpace(c.FormValue("taken_at")); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return fail(c, ErrPhotoTimeInvalid)
		}
		in.TakenAt = &t
	}
	file, err := header.Open()
	if err != nil {
		return fail(c, err)
	}
	defer file.Close()
	in.File = file
	p, err := ctrl.service.AddJobPhoto(c.Context(), workerID, jobID, in)
	if err != nil {
		return failProof(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(p)
}

// ListJobPhotos godoc
// @Summary The booking's photos, oldest first
// @Description The hirer sees every photo; a worker sees the ones they took. Each url works for 10 minutes (url_expires_at): list again for fresh links.
// @Tags Instant Work
// @Security BearerAuth
// @Produce json
// @Param id path string true "Booking id"
// @Success 200 {object} map[string]interface{} "photos, max_photos"
// @Failure 404 {object} map[string]string "INSTANT_JOB_NOT_FOUND"
// @Router /api/instant-work/jobs/{id}/photos [get]
func (ctrl *InstantWorkController) ListJobPhotos(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	photos, err := ctrl.service.ListJobPhotos(c.Context(), userID, jobID)
	if err != nil {
		return failProof(c, err)
	}
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	return c.JSON(fiber.Map{"photos": photos, "max_photos": maxPhotosPerJob})
}

// DeleteJobPhoto godoc
// @Summary Remove a photo I added in the last 10 minutes (worker)
// @Tags Instant Work
// @Security BearerAuth
// @Produce json
// @Param id path string true "Booking id"
// @Param photoId path string true "Photo id"
// @Success 204
// @Failure 404 {object} map[string]string "INSTANT_PHOTO_NOT_FOUND"
// @Failure 409 {object} map[string]string "INSTANT_PHOTO_DELETE_WINDOW_CLOSED"
// @Router /api/instant-work/jobs/{id}/photos/{photoId} [delete]
func (ctrl *InstantWorkController) DeleteJobPhoto(c *fiber.Ctx) error {
	workerID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	photoID, err := primitive.ObjectIDFromHex(c.Params("photoId"))
	if err != nil {
		return failProof(c, ErrPhotoNotFound)
	}
	if err := ctrl.service.DeleteJobPhoto(c.Context(), workerID, jobID, photoID); err != nil {
		return failProof(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// JobTimeline godoc
// @Summary The booking's timeline
// @Description Time-ordered events: booked, accepted, arrived (location_verified, distance_m), photos_added (photo_count, thumbnails), started, finished, paid (amount), cancelled. For the hirer and the booking's worker.
// @Tags Instant Work
// @Security BearerAuth
// @Produce json
// @Param id path string true "Booking id"
// @Success 200 {object} map[string]interface{} "events"
// @Failure 404 {object} map[string]string "INSTANT_JOB_NOT_FOUND"
// @Router /api/instant-work/jobs/{id}/timeline [get]
func (ctrl *InstantWorkController) JobTimeline(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	events, err := ctrl.service.JobTimeline(c.Context(), userID, jobID)
	if err != nil {
		return failProof(c, err)
	}
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	return c.JSON(fiber.Map{"events": events})
}

// GroupTimeline godoc
// @Summary The timeline of a booking for several workers (hirer)
// @Description Every worker's events merged in time order, each with its job_id and worker_name; one "booked" at the top.
// @Tags Instant Work
// @Security BearerAuth
// @Produce json
// @Param id path string true "Group id"
// @Success 200 {object} map[string]interface{} "events"
// @Failure 404 {object} map[string]string "INSTANT_GROUP_NOT_FOUND"
// @Router /api/instant-work/groups/{id}/timeline [get]
func (ctrl *InstantWorkController) GroupTimeline(c *fiber.Ctx) error {
	recruiterID, groupID, err := groupFrom(c)
	if err != nil {
		if errors.Is(err, ErrGroupNotFound) {
			return fail(c, err)
		}
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	events, err := ctrl.service.GroupTimeline(c.Context(), recruiterID, groupID)
	if err != nil {
		return fail(c, err)
	}
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	return c.JSON(fiber.Map{"events": events})
}
