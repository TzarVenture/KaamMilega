package instant_work

import (
	"context"
	"errors"
	"log"
	"strconv"
	"strings"
	"time"

	"km-backend/internal/common/apperr"
	"km-backend/internal/features/notification"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Uber/Zomato-style booking pushes: one updating notification per booking (the push service sets
// the tags), the worker's first ETA at accept, a single "almost there" alert, and the hirer's live
// tracker (iOS Live Activity, Android ongoing notification). The words come from the message
// table in notification/instant_push.go, in English and Hindi.

const (
	arrivingWithinM = 500           // "almost there" when the worker is this close to the pin...
	arrivingEtaMin  = 2             // ...or this many minutes away by road
	nearRemembered  = 3 * time.Hour // how long a worker counts as close for the tracker
)

// nearKey is one worker on one booking (a replacement worker starts again)
type nearKey struct{ job, worker primitive.ObjectID }

// arrivingSoon: the worker is close enough for the one "almost there" alert. An ETA of 0 means
// unknown, never "here".
func arrivingSoon(distM float64, eta *TravelInfo) bool {
	return distM <= arrivingWithinM || (eta != nil && eta.EtaMinutes > 0 && eta.EtaMinutes <= arrivingEtaMin)
}

// notifyText sends the table push key, with the English words in the in-app list
func (s *InstantWorkServiceImpl) notifyText(key string, args map[string]string, req notification.CreateNotificationRequest) {
	s.notify(notification.InstantRequest(key, args, req))
}

// workerPhoto is the worker's photo link for pushes, when it is a public https link
func (s *InstantWorkServiceImpl) workerPhoto(ctx context.Context, workerID primitive.ObjectID) string {
	w, err := s.repo.GetWorkerByUserID(ctx, workerID)
	if err != nil || w == nil || !strings.HasPrefix(w.Avatar, "https://") {
		return ""
	}
	return w.Avatar
}

// withImage adds the worker's photo to a push's metadata
func withImage(meta map[string]interface{}, photo string) map[string]interface{} {
	if photo != "" {
		meta["image"] = photo
	}
	return meta
}

// sendLive updates the hirer's live tracker. Finished and cancelled close it.
func (s *InstantWorkServiceImpl) sendLive(job *InstantJob, status string, etaMinutes int, photo string) {
	if s.liveOut == nil || job == nil {
		return
	}
	s.liveOut(notification.LiveUpdate{
		JobID:           job.ID,
		HirerID:         job.RecruiterID,
		Status:          status,
		EtaMinutes:      etaMinutes,
		WorkerFirstName: firstName(job.CandidateName),
		WorkerPhoto:     photo,
		// Searching (the worker dropped out) ends it too: a search that runs out sends nothing more
		End: status == notification.LiveFinished || status == notification.LiveCancelled || status == notification.LiveSearching,
	})
}

// sendLiveLookup is sendLive for a status change, looking up the worker's photo
func (s *InstantWorkServiceImpl) sendLiveLookup(ctx context.Context, job *InstantJob, status string) {
	if s.liveOut == nil || job == nil {
		return
	}
	photo := ""
	if job.CandidateID != nil {
		photo = s.workerPhoto(ctx, *job.CandidateID)
	}
	s.sendLive(job, status, 0, photo)
}

func etaMinutes(t *TravelInfo) int {
	if t == nil || t.EtaMinutes < 0 {
		return 0
	}
	return t.EtaMinutes
}

// afterClaim tells the hirer the worker is on the way, with the first drive time when maps can
// give one, and opens the live tracker. It runs in the background so accepting never waits on
// Google.
func (s *InstantWorkServiceImpl) afterClaim(job InstantJob, workerID primitive.ObjectID, actorName string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s.addWorkerTravel(ctx, &job, false)
	eta := etaMinutes(job.WorkerEta)
	photo := s.workerPhoto(ctx, workerID)
	args := map[string]string{"name": firstName(job.CandidateName), "skill": s.skillLabel(ctx, job.Skill), "address": job.Address}
	key := "claimed"
	if eta > 0 {
		key = "claimed_eta"
		args["eta"] = strconv.Itoa(eta)
	}
	s.notifyText(key, args, notification.CreateNotificationRequest{
		UserID:    job.RecruiterID,
		ActorID:   &workerID,
		ActorName: actorName,
		Link:      "/instant-milega?mode=hire",
		Metadata:  withImage(map[string]interface{}{"job_id": job.ID.Hex(), "skill": job.Skill}, photo),
	})
	s.sendLive(&job, notification.LiveOnTheWay, eta, photo)
}

// trackWorker follows a worker's location ping on the way to a booking: it refreshes the hirer's
// tracker (the push service passes ETA-only changes once a minute) and sends the one "almost
// there" alert. The drive time comes from the per-booking cache, so Google is asked at most once
// a minute per booking.
func (s *InstantWorkServiceImpl) trackWorker(ctx context.Context, workerID primitive.ObjectID, lat, lng float64) {
	job, err := s.repo.GetActiveJobForCandidate(ctx, workerID)
	if err != nil || job == nil || job.Status != JobStatusAccepted || job.ArrivedAt != nil {
		return
	}
	to, ok := pointOf(job.Location)
	if !ok {
		return
	}
	s.addWorkerTravel(ctx, job, false)
	eta := etaMinutes(job.WorkerEta)
	photo := s.workerPhoto(ctx, workerID)
	status := notification.LiveOnTheWay
	// Once close, the tracker stays "almost there" even if the worker drifts back over the line
	// looking for parking (a status flip would skip the once-a-minute throttle)
	key, now := nearKey{job: job.ID, worker: workerID}, time.Now()
	if _, wasNear := s.near.get(key, now, nearRemembered); wasNear {
		status = notification.LiveArriving
	}
	if arrivingSoon(distanceM(lat, lng, to.Lat, to.Lng), job.WorkerEta) {
		status = notification.LiveArriving
		s.near.put(key, true, now)
		first, err := s.repo.ClaimArrivingAlert(ctx, job.ID)
		if err != nil {
			log.Printf("instant work: arriving alert for %s: %v", job.ID.Hex(), err)
		}
		if first {
			s.notifyText("arriving", map[string]string{"name": firstName(job.CandidateName), "skill": s.skillLabel(ctx, job.Skill)},
				notification.CreateNotificationRequest{
					UserID:   job.RecruiterID,
					ActorID:  &workerID,
					Link:     "/instant-milega?mode=hire",
					Metadata: withImage(map[string]interface{}{"job_id": job.ID.Hex()}, photo),
				})
		}
	}
	s.sendLive(job, status, eta, photo)
}

// notifyOfferWithdrawn tells the worker whose phone is ringing with this booking that the hirer
// called it off; it replaces the ringing offer on their phone
func (s *InstantWorkServiceImpl) notifyOfferWithdrawn(ctx context.Context, job *InstantJob, workerID primitive.ObjectID) {
	s.notifyText("offer_withdrawn", map[string]string{"skill": s.skillLabel(ctx, job.Skill)}, notification.CreateNotificationRequest{
		UserID:   workerID,
		Link:     "/instant-milega",
		Metadata: map[string]interface{}{"job_id": job.ID.Hex()},
	})
}

// ClaimArrivingAlert marks the booking's "almost there" alert as sent; only the first call for a
// booking still on its way gets true, across restarts and servers
func (r *InstantWorkRepositoryImpl) ClaimArrivingAlert(ctx context.Context, jobID primitive.ObjectID) (bool, error) {
	res := r.conn(ctx).Exec(`UPDATE instant_jobs SET arriving_alerted_at = now()
		WHERE id = ? AND status = ? AND arriving_alerted_at IS NULL`, jobID.Hex(), string(JobStatusAccepted))
	return res.RowsAffected == 1, res.Error
}

// LiveActivityTokenRequest is the body of POST /jobs/:id/live-activity-token
type LiveActivityTokenRequest struct {
	// ActivityToken is the ActivityKit push token of the Live Activity the app started (hex)
	ActivityToken string `json:"activity_token"`
	// DeviceToken is this iPhone's FCM registration token (the one sent to /api/push/tokens)
	DeviceToken string `json:"device_token"`
}

var (
	ErrLiveTokenInvalid = invalid("activity_token or device_token is not valid")
	ErrLiveUnavailable  = apperr.New("INSTANT_LIVE_UNAVAILABLE", "live updates are not set up on the server yet")
)

// RegisterLiveActivity keeps the hirer's iOS Live Activity token for a booking still under way, so
// the server can update it (push_flow.go sendLive). Finished and cancelled bookings are refused.
func (s *InstantWorkServiceImpl) RegisterLiveActivity(ctx context.Context, userID, jobID primitive.ObjectID, req LiveActivityTokenRequest) error {
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return err
	}
	if job == nil || job.RecruiterID != userID {
		return ErrJobNotFound
	}
	switch job.Status {
	case JobStatusAccepted, JobStatusInProgress: // started at accept; a search that ends would leave it open
	default:
		return ErrJobWrongState
	}
	err = notification.SaveLiveActivityToken(ctx, jobID, userID, strings.TrimSpace(req.ActivityToken), strings.TrimSpace(req.DeviceToken))
	switch {
	case errors.Is(err, notification.ErrLiveOff):
		return ErrLiveUnavailable
	case err != nil && apperr.CodeOf(err) == "PUSH_TOKEN_INVALID":
		return ErrLiveTokenInvalid
	}
	return err
}

// RegisterLiveActivity godoc
// @Summary Register the hirer's iOS Live Activity for a booking
// @Description The app starts a Live Activity when the booking is accepted, then sends its ActivityKit push token and the phone's FCM token here. The server then keeps it up to date (status, ETA, worker first name and photo) and ends it when the booking finishes or is cancelled. Hirer only.
// @Tags instant-work
// @Accept json
// @Produce json
// @Param id path string true "Booking (job) ID"
// @Param body body LiveActivityTokenRequest true "activity_token (hex) and device_token (FCM)"
// @Success 200 {object} map[string]bool
// @Failure 400 {object} map[string]string "INSTANT_JOB_INVALID"
// @Failure 404 {object} map[string]string "not this hirer's booking"
// @Failure 409 {object} map[string]string "INSTANT_JOB_WRONG_STATE: booking already ended"
// @Router /api/instant-work/jobs/{id}/live-activity-token [post]
func (ctrl *InstantWorkController) RegisterLiveActivity(c *fiber.Ctx) error {
	userID, err := parseUserID(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(apperr.Body(err))
	}
	jobID, err := jobIDParam(c)
	if err != nil {
		return fail(c, err)
	}
	var req LiveActivityTokenRequest
	if err := c.BodyParser(&req); err != nil {
		return fail(c, ErrLiveTokenInvalid)
	}
	if err := ctrl.service.RegisterLiveActivity(c.Context(), userID, jobID, req); err != nil {
		if errors.Is(err, ErrLiveUnavailable) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(apperr.Body(err))
		}
		return fail(c, err)
	}
	return c.JSON(fiber.Map{"registered": true})
}
