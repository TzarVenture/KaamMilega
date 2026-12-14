package push

import (
	"context"
	"log"
	"strconv"
	"sync"
	"time"

	"km-backend/internal/features/notification"

	"firebase.google.com/go/v4/messaging"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Live booking tracker. iOS: a Live Activity the app starts and registers (its ActivityKit push
// token plus the phone's FCM token); updates go through FCM's APNs Live Activity support.
// Android: a data-only "instant_live_update" the app turns into an ongoing notification.

const (
	liveTypeAndroid  = "instant_live_update"
	liveEtaEvery     = time.Minute      // ETA-only refreshes, at most this often per booking
	liveDismissAfter = 15 * time.Minute // the ended tracker stays on the lock screen this long
	liveStaleAfter   = 10 * time.Minute // iOS greys the tracker out when no update came for this long
	liveTokenTTL     = 24 * time.Hour
	maxLiveToken     = 512
)

// LiveToken is one iOS Live Activity registered for a booking
type LiveToken struct {
	JobID         primitive.ObjectID `bson:"job_id"`
	UserID        primitive.ObjectID `bson:"user_id"`
	ActivityToken string             `bson:"activity_token"`
	DeviceToken   string             `bson:"device_token"`
	CreatedAt     time.Time          `bson:"created_at"`
}

// liveThrottle lets every status change through and ETA-only refreshes once a minute per booking
type liveThrottle struct {
	mu   sync.Mutex
	last map[primitive.ObjectID]liveMark
}

type liveMark struct {
	status string
	at     time.Time
}

// allow reports whether the update goes now, and whether its status is new
func (t *liveThrottle) allow(job primitive.ObjectID, status string, end bool, now time.Time) (ok, changed bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.last == nil {
		t.last = map[primitive.ObjectID]liveMark{}
	}
	prev, seen := t.last[job]
	if end {
		delete(t.last, job)
		return true, true
	}
	changed = !seen || prev.status != status
	if !changed && now.Sub(prev.at) < liveEtaEvery {
		return false, false
	}
	t.last[job] = liveMark{status: status, at: now}
	// Bookings that never end through here (the server restarted meanwhile) are dropped later
	if len(t.last) > 5000 {
		for k, m := range t.last {
			if now.Sub(m.at) > 6*time.Hour {
				delete(t.last, k)
			}
		}
	}
	return true, changed
}

// SendLive implements notification.LiveSender
func (s *Service) SendLive(u notification.LiveUpdate) {
	if s.fcm == nil || u.JobID.IsZero() {
		return
	}
	ok, changed := s.live.allow(u.JobID, u.Status, u.End, s.now())
	if !ok {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := s.deliverLive(ctx, u, changed); err != nil {
			log.Printf("[push] live update %s: %v", u.JobID.Hex(), err)
		}
	}()
}

// SaveLiveActivityToken implements notification.LiveSender
func (s *Service) SaveLiveActivityToken(ctx context.Context, jobID, userID primitive.ObjectID, activityToken, deviceToken string) error {
	if !validLiveToken(activityToken) || !validToken(deviceToken) {
		return ErrInvalidToken
	}
	return s.repo.SaveLiveToken(ctx, LiveToken{JobID: jobID, UserID: userID, ActivityToken: activityToken, DeviceToken: deviceToken, CreatedAt: s.now()})
}

// ActivityKit push tokens are hex
func validLiveToken(t string) bool {
	if len(t) < 16 || len(t) > maxLiveToken {
		return false
	}
	for _, r := range t {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

func (s *Service) deliverLive(ctx context.Context, u notification.LiveUpdate, statusChanged bool) error {
	now := s.now()
	// iOS Live Activities
	acts, err := s.repo.LiveTokens(ctx, u.JobID)
	if err != nil {
		return err
	}
	for _, t := range acts {
		if _, err := s.fcm.Send(ctx, liveActivityMessage(u, t, statusChanged, now)); err != nil {
			log.Printf("[push] live activity of %s: %v", u.JobID.Hex(), err)
		}
	}
	if u.End {
		if err := s.repo.DeleteLiveTokens(ctx, u.JobID); err != nil {
			log.Printf("[push] forgetting live activities of %s: %v", u.JobID.Hex(), err)
		}
	}

	// Android phones of the hirer: data only, never the web (Chrome would show a "site updated in
	// the background" notice) and never iOS (the Live Activity covers it). Behind a switch: an app
	// that doesn't draw them would only be woken up for nothing.
	if !s.liveAndroid {
		return nil
	}
	hirer, err := s.users.FindUserByID(ctx, u.HirerID.Hex())
	if err != nil || hirer == nil {
		return nil
	}
	tokens, err := s.repo.ForSession(ctx, hirer.ID, hirer.SessionVersion)
	if err != nil {
		return err
	}
	var android []string
	for _, t := range tokens {
		if t.Platform == PlatformAndroid {
			android = append(android, t.Token)
		}
	}
	if len(android) == 0 {
		return nil
	}
	resp, err := s.fcm.SendEachForMulticast(ctx, androidLiveMessage(u, android))
	if err != nil {
		return err
	}
	var dead []string
	for i, r := range resp.Responses {
		if r != nil && !r.Success && i < len(android) && (messaging.IsUnregistered(r.Error) || messaging.IsSenderIDMismatch(r.Error)) {
			dead = append(dead, android[i])
		}
	}
	return s.repo.DeleteTokens(ctx, dead)
}

func liveEvent(u notification.LiveUpdate) string {
	if u.End {
		return "end"
	}
	return "update"
}

// liveActivityMessage is one Live Activity update through FCM. content-state keys are camelCase
// so the app's Swift ContentState decodes them as they are.
func liveActivityMessage(u notification.LiveUpdate, t LiveToken, statusChanged bool, now time.Time) *messaging.Message {
	state := map[string]interface{}{
		"status":          u.Status,
		"etaMinutes":      u.EtaMinutes,
		"workerFirstName": u.WorkerFirstName,
		"workerPhoto":     u.WorkerPhoto,
		"step":            notification.LiveStep(u.Status),
		"steps":           notification.LiveSteps,
	}
	aps := map[string]interface{}{
		"timestamp":     now.Unix(),
		"event":         liveEvent(u),
		"content-state": state,
	}
	if u.End {
		aps["dismissal-date"] = now.Add(liveDismissAfter).Unix()
	} else {
		aps["stale-date"] = now.Add(liveStaleAfter).Unix()
	}
	// Status changes are urgent; ETA refreshes use the low priority Apple doesn't ration as hard
	priority := "5"
	if statusChanged {
		priority = "10"
	}
	return &messaging.Message{
		Token: t.DeviceToken,
		APNS: &messaging.APNSConfig{
			LiveActivityToken: t.ActivityToken,
			Headers:           map[string]string{"apns-push-type": "liveactivity", "apns-priority": priority},
			Payload:           &messaging.APNSPayload{Aps: &messaging.Aps{CustomData: aps}},
		},
	}
}

// androidLiveMessage is the data-only tracker update for the hirer's Android phones
func androidLiveMessage(u notification.LiveUpdate, tokens []string) *messaging.MulticastMessage {
	ttl := liveEtaEvery * 2 // an old position is worthless
	if u.End {
		ttl = time.Hour
	}
	return &messaging.MulticastMessage{
		Tokens: tokens,
		Data: map[string]string{
			"type":              liveTypeAndroid,
			"event":             liveEvent(u),
			"job_id":            u.JobID.Hex(),
			"status":            u.Status,
			"eta_minutes":       strconv.Itoa(u.EtaMinutes),
			"worker_first_name": u.WorkerFirstName,
			"worker_photo":      u.WorkerPhoto,
			"step":              strconv.Itoa(notification.LiveStep(u.Status)),
			"steps":             strconv.Itoa(notification.LiveSteps),
			"screen":            "booking",
		},
		Android: &messaging.AndroidConfig{Priority: "high", TTL: &ttl},
	}
}
