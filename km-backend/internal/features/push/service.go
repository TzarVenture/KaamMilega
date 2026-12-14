package push

import (
	"context"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"km-backend/internal/config"
	"km-backend/internal/features/notification"
	"km-backend/internal/features/user"

	"firebase.google.com/go/v4/messaging"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// messenger is the part of the FCM client the service uses (an interface so tests can fake it)
type messenger interface {
	SendEachForMulticast(ctx context.Context, m *messaging.MulticastMessage) (*messaging.BatchResponse, error)
	Send(ctx context.Context, m *messaging.Message) (string, error)
}

// userLookup is satisfied by user.UserRepository
type userLookup interface {
	FindUserByID(ctx context.Context, id string) (*user.User, error)
}

type Service struct {
	repo        Repository
	users       userLookup
	fcm         messenger // nil when Firebase credentials are not configured
	frontendURL string
	offerRing   bool // ENABLE_INSTANT_OFFER_RING: offers data-only on Android (see buildMessage)
	liveAndroid bool // ENABLE_INSTANT_LIVE_UPDATES: data-only tracker updates to hirers' Android phones (live.go)
	now         func() time.Time

	live     liveThrottle // live tracker: ETA-only updates once a minute per booking

	testMu   sync.Mutex
	lastTest map[string]time.Time
}

func NewService(repo Repository, users user.UserRepository, cfg *config.Config) *Service {
	s := &Service{
		repo:        repo,
		users:       users,
		frontendURL: strings.TrimRight(cfg.FrontendURL, "/"),
		offerRing:   cfg.InstantOfferRingEnabled,
		liveAndroid: cfg.InstantLiveEnabled,
		now:         time.Now,
	}
	client, err := newFCMClient(cfg)
	switch {
	case err != nil:
		log.Printf("[push] disabled: %v", err)
	case client == nil:
		log.Println("[push] off: set FIREBASE_CREDENTIALS_FILE or FIREBASE_CREDENTIALS_JSON to send push notifications")
	default:
		s.fcm = client
		log.Println("[push] Firebase Cloud Messaging ready")
	}
	return s
}

// Enabled reports whether pushes can be sent (devices can register either way)
func (s *Service) Enabled() bool { return s.fcm != nil }

// Register stores (or refreshes) the device token for the signed-in user. Browsers call it
// every time the site opens, which keeps last_seen_at fresh and moves a shared browser's token
// to whoever is signed in now.
func (s *Service) Register(ctx context.Context, userID string, req RegisterRequest, userAgent string) error {
	token := strings.TrimSpace(req.Token)
	if !validToken(token) {
		return ErrInvalidToken
	}
	platform := strings.ToLower(strings.TrimSpace(req.Platform))
	if platform == "" {
		platform = PlatformWeb
	}
	if platform != PlatformWeb && platform != PlatformAndroid && platform != PlatformIOS {
		return ErrInvalidPlatform
	}
	u, err := s.users.FindUserByID(ctx, userID)
	if err != nil || u == nil {
		return ErrUnknownUser
	}
	if err := s.repo.Upsert(ctx, &Token{
		UserID:         u.ID,
		Token:          token,
		Platform:       platform,
		UserAgent:      truncate(userAgent, 300),
		SessionVersion: u.SessionVersion,
		LastSeenAt:     s.now(),
	}); err != nil {
		return err
	}
	return s.repo.Trim(ctx, u.ID, maxTokensPerUser)
}

// Unregister removes the device token (sign-out, or push switched off in this browser)
func (s *Service) Unregister(ctx context.Context, userID string, req UnregisterRequest) error {
	token := strings.TrimSpace(req.Token)
	if !validToken(token) {
		return ErrInvalidToken
	}
	id, err := primitive.ObjectIDFromHex(userID)
	if err != nil {
		return ErrUnknownUser
	}
	return s.repo.Delete(ctx, id, token)
}

// TestResult reports a test push to the user's own devices
type TestResult struct {
	Devices int `json:"devices"`
	Sent    int `json:"sent"`
	Failed  int `json:"failed"`
}

// SendTest sends a real push to the signed-in user's own registered devices so they (or
// support) can check delivery end to end. It ignores the account push switch on purpose: the
// user asked for it explicitly. Rate limited per user.
func (s *Service) SendTest(ctx context.Context, userID string) (*TestResult, error) {
	if s.fcm == nil {
		return nil, ErrPushDisabled
	}
	if !s.allowTest(userID) {
		return nil, ErrTestTooSoon
	}
	u, err := s.users.FindUserByID(ctx, userID)
	if err != nil || u == nil {
		return nil, ErrUnknownUser
	}
	tokens, err := s.repo.ForSession(ctx, u.ID, u.SessionVersion)
	if err != nil {
		return nil, err
	}
	res := &TestResult{Devices: len(tokens)}
	if len(tokens) == 0 {
		return res, nil
	}
	list := make([]string, len(tokens))
	for i, t := range tokens {
		list[i] = t.Token
	}
	n := &notification.Notification{
		ID:       primitive.NewObjectID(),
		UserID:   u.ID,
		Type:     "push_test",
		Category: notification.CategorySystem,
		Title:    "Notifications are working",
		Message:  "This is a test from KaamMilega. You’ll get alerts like this for messages and application updates.",
		Link:     "/settings?tab=notifications",
	}
	resp, err := s.fcm.SendEachForMulticast(ctx, s.buildMessage(n, list, u.Settings.Language))
	if err != nil {
		return nil, err
	}
	var dead []string
	for i, r := range resp.Responses {
		if r != nil && r.Success {
			res.Sent++
			continue
		}
		res.Failed++
		if r != nil && i < len(list) && (messaging.IsUnregistered(r.Error) || messaging.IsSenderIDMismatch(r.Error)) {
			dead = append(dead, list[i])
		}
	}
	return res, s.repo.DeleteTokens(ctx, dead)
}

const testInterval = 30 * time.Second

func (s *Service) allowTest(userID string) bool {
	s.testMu.Lock()
	defer s.testMu.Unlock()
	if s.lastTest == nil {
		s.lastTest = map[string]time.Time{}
	}
	now := s.now()
	if last, ok := s.lastTest[userID]; ok && now.Sub(last) < testInterval {
		return false
	}
	s.lastTest[userID] = now
	return true
}

// Push implements notification.PushSender: it returns at once and delivers in the background.
func (s *Service) Push(n *notification.Notification) {
	if s.fcm == nil || n == nil {
		return
	}
	copied := *n
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := s.deliver(ctx, &copied); err != nil {
			log.Printf("[push] notification %s: %v", copied.ID.Hex(), err)
		}
	}()
}

func (s *Service) deliver(ctx context.Context, n *notification.Notification) error {
	u, err := s.users.FindUserByID(ctx, n.UserID.Hex())
	if err != nil || u == nil {
		return nil // user gone: nothing to deliver
	}
	if !user.IsActiveAccount(u.AccountStatus) {
		return nil
	}
	// The member's push categories and quiet hours (bookings and safety always go out)
	prefs, err := s.repo.GetPrefs(ctx, u.ID)
	if err != nil {
		log.Printf("[push] preferences of %s: %v", u.ID.Hex(), err)
		prefs = nil
	}
	if !allowPush(n.Type, u.Settings.PushNotifications, prefs, s.now()) {
		return nil
	}
	tokens, err := s.repo.ForSession(ctx, u.ID, u.SessionVersion)
	if err != nil || len(tokens) == 0 {
		return err
	}
	list := make([]string, len(tokens))
	for i, t := range tokens {
		list[i] = t.Token
	}

	resp, err := s.fcm.SendEachForMulticast(ctx, s.buildMessage(n, list, u.Settings.Language))
	if err != nil {
		return err
	}
	var dead []string
	for i, r := range resp.Responses {
		if r == nil || r.Success || i >= len(list) {
			continue
		}
		// Only errors that prove the token itself is dead; a bad payload must not wipe devices
		if messaging.IsUnregistered(r.Error) || messaging.IsSenderIDMismatch(r.Error) {
			dead = append(dead, list[i])
		} else {
			log.Printf("[push] send to a device of %s failed: %v", u.ID.Hex(), r.Error)
		}
	}
	return s.repo.DeleteTokens(ctx, dead)
}

const (
	maxTitle = 80
	maxBody  = 180
	pushTTL  = 24 * time.Hour
)

// Instant Milega pushes. Their data carries the booking's id (and an offer's deadline) so the
// app can open the right screen straight from the push, and they are sent as urgent.
const (
	instantTypePrefix   = "instant_job_"
	instantOfferType    = "instant_job_offer"
	instantUpdatesChan  = "instant_updates" // Android channel the app creates for booking updates
	maxOfferTTL         = 2 * time.Minute   // an offer lasts 60 s; a later push is useless
	defaultOfferTTL     = time.Minute       // when the deadline can't be read
	maxInstantDataValue = 64
)

const (
	instantGroupPrefix = "instant_group_"
	maxImageURL        = 1024
)

// instantDataKeys are the metadata fields copied into an Instant push's data. screen says which
// page tapping opens (the table's screen when the booking code didn't set one)
var instantDataKeys = []string{"job_id", "group_id", "offer_expires_at", "screen"}

// isUrgentInstant: booking pushes (not pass or other Instant pushes) are sent high priority
func isUrgentInstant(typ string) bool {
	return strings.HasPrefix(typ, instantTypePrefix) || strings.HasPrefix(typ, instantGroupPrefix)
}

// pushImage is the metadata image when it is a public https link
func pushImage(n *notification.Notification) string {
	img, _ := n.Metadata["image"].(string)
	if !strings.HasPrefix(img, "https://") || len(img) > maxImageURL || strings.ContainsAny(img, " \r\n\t") {
		return ""
	}
	return img
}

// bookingTag is the notification a booking push replaces on the phone: one per booking, the offer
// its own, and anything without a booking stands alone ("" then)
func bookingTag(kind int, data map[string]string) string {
	switch {
	case kind == notification.TagOffer && data["job_id"] != "":
		return "km-offer-" + data["job_id"]
	case kind == notification.TagBooking && data["screen"] == "group" && data["group_id"] != "":
		return "km-group-" + data["group_id"] // a group push replaces the group's earlier one
	case kind == notification.TagBooking && data["job_id"] != "":
		return "km-job-" + data["job_id"]
	case kind == notification.TagBooking && data["group_id"] != "":
		return "km-group-" + data["group_id"]
	}
	return ""
}

// offerTTL is how long FCM may keep trying to deliver an offer: until its deadline, never longer
// than maxOfferTTL, and 0 ("now or never") once the deadline has passed.
func offerTTL(deadline string, now time.Time) time.Duration {
	at, err := time.Parse(time.RFC3339, deadline)
	if err != nil {
		return defaultOfferTTL
	}
	d := at.Sub(now).Truncate(time.Second)
	if d < 0 {
		return 0
	}
	return min(d, maxOfferTTL)
}

// buildMessage turns an in-app notification into one FCM message for all of the user's devices,
// worded in lang when it is an Instant push from the message table.
func (s *Service) buildMessage(n *notification.Notification, tokens []string, lang string) *messaging.MulticastMessage {
	title := strings.TrimSpace(n.Title)
	if title == "" {
		title = strings.TrimSpace(n.ActorName)
	}
	if title == "" {
		title = "KaamMilega"
	}
	body := strings.TrimSpace(n.Message)
	msgKey, _ := n.Metadata["msg"].(string)
	spec, hasSpec := notification.LookupInstant(msgKey)
	if hasSpec {
		if t, b, ok := notification.RenderInstant(msgKey, lang, notification.InstantArgs(n.Metadata)); ok {
			title, body = t, b
		}
	}
	title = truncate(title, maxTitle)
	body = truncate(body, maxBody)
	path := safePath(n)

	isChat := n.Type == notification.TypeChatMessage
	// One alert per conversation: later messages from the same person replace the earlier one
	tag := "km-" + n.ID.Hex()
	if isChat && n.ActorID != nil && !n.ActorID.IsZero() {
		tag = "km-chat-" + n.ActorID.Hex()
	}
	urgency, priority := "normal", "normal"
	if isChat {
		urgency, priority = "high", "high"
	}
	ttl := pushTTL
	data := map[string]string{
		"notification_id": n.ID.Hex(),
		"type":            n.Type,
		"category":        n.Category,
		"link":            path,
	}
	isInstant := isUrgentInstant(n.Type)
	isOffer := n.Type == instantOfferType
	if isInstant || hasSpec {
		for _, k := range instantDataKeys {
			if v, ok := n.Metadata[k].(string); ok && v != "" && len(v) <= maxInstantDataValue {
				data[k] = v
			}
		}
	}
	if isInstant {
		urgency, priority = "high", "high"
	}
	tagKind := notification.TagOwn
	if hasSpec {
		tagKind = spec.Tag
		data["msg"] = msgKey
		if data["screen"] == "" && spec.Screen != "" {
			data["screen"] = spec.Screen
		}
		if spec.Action != "" {
			data["action_category"] = spec.Action
		}
		// The worker's first name: the app draws its first letter when there is no photo
		if name := notification.InstantArgs(n.Metadata)["name"]; name != "" && len(name) <= maxInstantDataValue {
			data["name"] = name
		}
	} else if isOffer {
		tagKind = notification.TagOffer
	} else if isInstant {
		tagKind = notification.TagBooking
	}
	collapse := bookingTag(tagKind, data)
	if collapse != "" {
		tag = collapse
	}
	image := pushImage(n)
	if image != "" {
		data["image"] = image
	}
	timeSensitive := isOffer || (hasSpec && spec.TimeSensitive)
	if isOffer {
		ttl = offerTTL(data["offer_expires_at"], s.now())
		// The app draws the offer itself on Android (see below), so it needs the words too
		data["title"], data["body"] = title, body
	}

	// The site's service worker opens data.link on its own origin when the notification is
	// clicked. FCM only accepts https links here, so local http development leaves it out.
	var fcmOptions *messaging.WebpushFCMOptions
	if strings.HasPrefix(s.frontendURL, "https://") {
		fcmOptions = &messaging.WebpushFCMOptions{Link: s.frontendURL + path}
	}

	msg := &messaging.MulticastMessage{
		Tokens:       tokens,
		Notification: &messaging.Notification{Title: title, Body: body},
		Data:         data,
		Webpush: &messaging.WebpushConfig{
			Headers: map[string]string{"TTL": strconv.Itoa(int(ttl / time.Second)), "Urgency": urgency},
			Notification: &messaging.WebpushNotification{
				Title:    title,
				Body:     body,
				Icon:     s.frontendURL + "/kaammilega-logo-icon.png",
				Tag:      tag,
				Renotify: isChat,
			},
			FCMOptions: fcmOptions,
		},
		Android: &messaging.AndroidConfig{
			Priority: priority,
			TTL:      &ttl,
			Notification: &messaging.AndroidNotification{
				Tag: tag,
			},
		},
		// iOS: default sound, and one thread per conversation in Notification Centre
		APNS: &messaging.APNSConfig{
			Payload: &messaging.APNSPayload{
				Aps: &messaging.Aps{Sound: "default", ThreadID: tag},
			},
		},
	}

	if isInstant || hasSpec {
		msg.APNS.Headers = map[string]string{"apns-push-type": "alert"}
		if isInstant {
			msg.APNS.Headers["apns-priority"] = "10"
		}
		// iOS replaces the booking's earlier alert instead of stacking a new one
		if collapse != "" {
			msg.APNS.Headers["apns-collapse-id"] = collapse
		}
	}
	if isOffer {
		// It stops trying once the offer has ended (Android and the web stop through the TTL above)
		msg.APNS.Headers["apns-expiration"] = strconv.FormatInt(s.now().Add(ttl).Unix(), 10)
	}
	if timeSensitive {
		// iOS: shows through Focus modes. Aps.CustomData is written inside the aps dictionary,
		// which is where Apple reads interruption-level.
		msg.APNS.Payload.Aps.CustomData = map[string]interface{}{"interruption-level": "time-sensitive"}
	}
	if hasSpec && spec.Action != "" {
		msg.APNS.Payload.Aps.Category = spec.Action
		msg.Android.Notification.ClickAction = spec.Action
	}
	if image != "" {
		msg.Android.Notification.ImageURL = image
		msg.Webpush.Notification.Image = image
		msg.APNS.FCMOptions = &messaging.APNSFCMOptions{ImageURL: image}
		msg.APNS.Payload.Aps.MutableContent = true
	}
	switch {
	case isOffer && s.offerRing:
		// A kaam offer has to ring loudly and open full screen over the lock screen, like a ride
		// app. Android only allows that when the app shows the alert itself, so the offer goes
		// to Android as data only (title and body are in data) and the app raises it on its
		// instant_offers channel. Without the top-level notification, iOS needs its own alert.
		msg.Notification = nil
		msg.Android.Notification = nil
		msg.APNS.Payload.Aps.Alert = &messaging.ApsAlert{Title: title, Body: body}
	case isInstant:
		// Android falls back to the app's default channel until the app creates this one
		msg.Android.Notification.ChannelID = instantUpdatesChan
	}
	return msg
}

// safePath returns an in-site path for the notification (mirrors the website's
// sanitizeNotificationLink) and refuses anything that could leave kaammilega.com.
func safePath(n *notification.Notification) string {
	if n.Type == "connection_accepted" && n.ActorID != nil && !n.ActorID.IsZero() {
		return "/profile/" + n.ActorID.Hex()
	}
	link := strings.TrimSpace(n.Link)
	if link == "" || !strings.HasPrefix(link, "/") || strings.HasPrefix(link, "//") ||
		strings.ContainsAny(link, "\\\r\n\t ") || len(link) > 512 {
		return "/notifications"
	}
	switch {
	case strings.HasPrefix(link, "/candidate/applications"), strings.HasPrefix(link, "/candidate/application"):
		link = "/applications" + strings.TrimPrefix(strings.TrimPrefix(link, "/candidate/applications"), "/candidate/application")
	case strings.HasPrefix(link, "/candidate/interviews"), strings.HasPrefix(link, "/candidate/interview"):
		link = "/interviews" + strings.TrimPrefix(strings.TrimPrefix(link, "/candidate/interviews"), "/candidate/interview")
	case strings.HasPrefix(link, "/candidate/profile"):
		link = "/profile" + strings.TrimPrefix(link, "/candidate/profile")
	}
	return link
}

func validToken(t string) bool {
	if len(t) < minTokenLength || len(t) > maxTokenLength {
		return false
	}
	for _, r := range t {
		if r <= ' ' || r == 0x7f {
			return false
		}
	}
	return true
}

func truncate(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:max-1])) + "…"
}
