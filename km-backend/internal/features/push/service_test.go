package push

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"km-backend/internal/config"
	"km-backend/internal/features/notification"
	"km-backend/internal/features/user"

	"firebase.google.com/go/v4/messaging"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type fakeRepo struct {
	tokens  map[string]Token
	deleted []string
	prefs   map[primitive.ObjectID]Preferences
	live    []LiveToken
	legacy  map[primitive.ObjectID]*bool
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{tokens: map[string]Token{}, prefs: map[primitive.ObjectID]Preferences{}, legacy: map[primitive.ObjectID]*bool{}}
}

func (f *fakeRepo) GetPrefs(_ context.Context, userID primitive.ObjectID) (*Preferences, error) {
	if p, ok := f.prefs[userID]; ok {
		return &p, nil
	}
	return nil, nil
}
func (f *fakeRepo) SavePrefs(_ context.Context, p *Preferences, legacyPush bool) error {
	f.prefs[p.UserID] = *p
	f.legacy[p.UserID] = &legacyPush
	return nil
}

func (f *fakeRepo) Upsert(_ context.Context, t *Token) error { f.tokens[t.Token] = *t; return nil }
func (f *fakeRepo) Delete(_ context.Context, userID primitive.ObjectID, token string) error {
	if t, ok := f.tokens[token]; ok && t.UserID == userID {
		delete(f.tokens, token)
	}
	return nil
}
func (f *fakeRepo) DeleteTokens(_ context.Context, tokens []string) error {
	f.deleted = append(f.deleted, tokens...)
	for _, t := range tokens {
		delete(f.tokens, t)
	}
	return nil
}
func (f *fakeRepo) ForSession(_ context.Context, userID primitive.ObjectID, sv int) ([]Token, error) {
	var out []Token
	for _, t := range f.tokens {
		if t.UserID == userID && t.SessionVersion == sv {
			out = append(out, t)
		}
	}
	return out, nil
}
func (f *fakeRepo) Trim(context.Context, primitive.ObjectID, int) error { return nil }

type fakeUsers map[string]*user.User

func (f fakeUsers) FindUserByID(_ context.Context, id string) (*user.User, error) {
	if u, ok := f[id]; ok {
		return u, nil
	}
	return nil, errors.New("not found")
}

type fakeFCM struct {
	calls  []*messaging.MulticastMessage
	single []*messaging.Message
	fail  error
}

func (f *fakeFCM) SendEachForMulticast(_ context.Context, m *messaging.MulticastMessage) (*messaging.BatchResponse, error) {
	f.calls = append(f.calls, m)
	resp := &messaging.BatchResponse{}
	for range m.Tokens {
		resp.Responses = append(resp.Responses, &messaging.SendResponse{Success: f.fail == nil, Error: f.fail})
	}
	return resp, nil
}

const tokA = "token-aaaaaaaaaaaaaaaaaaaaaaaa"
const tokB = "token-bbbbbbbbbbbbbbbbbbbbbbbb"

func setup(u *user.User) (*Service, *fakeRepo, *fakeFCM) {
	repo, fcm := newFakeRepo(), &fakeFCM{}
	s := &Service{repo: repo, users: fakeUsers{u.ID.Hex(): u}, fcm: fcm, frontendURL: "https://kaammilega.com", now: time.Now}
	return s, repo, fcm
}

func activeUser() *user.User {
	u := &user.User{ID: primitive.NewObjectID(), SessionVersion: 3}
	u.Settings.PushNotifications = true
	return u
}

func TestRegisterValidatesAndRecordsSession(t *testing.T) {
	u := activeUser()
	s, repo, _ := setup(u)
	ctx := context.Background()

	if err := s.Register(ctx, u.ID.Hex(), RegisterRequest{Token: "short"}, ""); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("short token: got %v", err)
	}
	if err := s.Register(ctx, u.ID.Hex(), RegisterRequest{Token: "token with spaces in it ......"}, ""); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("token with spaces: got %v", err)
	}
	if err := s.Register(ctx, u.ID.Hex(), RegisterRequest{Token: tokA, Platform: "blackberry"}, ""); !errors.Is(err, ErrInvalidPlatform) {
		t.Fatalf("bad platform: got %v", err)
	}
	if err := s.Register(ctx, primitive.NewObjectID().Hex(), RegisterRequest{Token: tokA}, ""); !errors.Is(err, ErrUnknownUser) {
		t.Fatalf("unknown user: got %v", err)
	}
	if err := s.Register(ctx, u.ID.Hex(), RegisterRequest{Token: "  " + tokA + "  ", Platform: "Android"}, "UA"); err != nil {
		t.Fatal(err)
	}
	got := repo.tokens[tokA]
	if got.UserID != u.ID || got.Platform != PlatformAndroid || got.SessionVersion != 3 {
		t.Fatalf("stored %+v", got)
	}
}

func TestUnregisterOnlyOwnToken(t *testing.T) {
	u := activeUser()
	s, repo, _ := setup(u)
	repo.tokens[tokA] = Token{UserID: primitive.NewObjectID(), Token: tokA}
	if err := s.Unregister(context.Background(), u.ID.Hex(), UnregisterRequest{Token: tokA}); err != nil {
		t.Fatal(err)
	}
	if _, ok := repo.tokens[tokA]; !ok {
		t.Fatal("another user's token must not be removed")
	}
}

func TestDeliverRules(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(u *user.User)
		sends  bool
	}{
		{"active with push on", func(u *user.User) {}, true},
		{"push switched off", func(u *user.User) { u.Settings.PushNotifications = false }, false},
		{"deactivated", func(u *user.User) { u.AccountStatus = user.AccountDeactivated }, false},
		{"signed out everywhere since", func(u *user.User) { u.SessionVersion = 4 }, false},
	}
	for _, tc := range cases {
		u := activeUser()
		s, repo, fcm := setup(u)
		repo.tokens[tokA] = Token{UserID: u.ID, Token: tokA, SessionVersion: 3}
		tc.mutate(u)
		n := &notification.Notification{ID: primitive.NewObjectID(), UserID: u.ID, Title: "Hi", Message: "There", Link: "/jobs"}
		if err := s.deliver(context.Background(), n); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if (len(fcm.calls) == 1) != tc.sends {
			t.Errorf("%s: sent=%v, want %v", tc.name, len(fcm.calls) == 1, tc.sends)
		}
	}
}

func TestDeliverKeepsTokensOnNonTokenErrors(t *testing.T) {
	u := activeUser()
	s, repo, fcm := setup(u)
	repo.tokens[tokA] = Token{UserID: u.ID, Token: tokA, SessionVersion: 3}
	repo.tokens[tokB] = Token{UserID: u.ID, Token: tokB, SessionVersion: 3}
	fcm.fail = errors.New("quota exceeded")
	n := &notification.Notification{ID: primitive.NewObjectID(), UserID: u.ID, Title: "Hi"}
	if err := s.deliver(context.Background(), n); err != nil {
		t.Fatal(err)
	}
	if len(repo.deleted) != 0 || len(repo.tokens) != 2 {
		t.Fatalf("tokens must survive a non-token error, deleted %v", repo.deleted)
	}
}

func TestBuildMessage(t *testing.T) {
	u := activeUser()
	s, _, _ := setup(u)
	actor := primitive.NewObjectID()
	n := &notification.Notification{
		ID: primitive.NewObjectID(), UserID: u.ID, ActorID: &actor, ActorName: "Priya",
		Type: notification.TypeChatMessage, Category: notification.CategoryMessages,
		Message: strings.Repeat("x", 300), Link: "/chat?user=1",
	}
	m := s.buildMessage(n, []string{tokA}, "en")
	if m.Notification.Title != "Priya" {
		t.Errorf("title falls back to actor, got %q", m.Notification.Title)
	}
	if len([]rune(m.Notification.Body)) > maxBody {
		t.Errorf("body not truncated: %d", len([]rune(m.Notification.Body)))
	}
	if m.Webpush.FCMOptions.Link != "https://kaammilega.com/chat?user=1" {
		t.Errorf("link %q", m.Webpush.FCMOptions.Link)
	}
	if m.Webpush.Notification.Tag != "km-chat-"+actor.Hex() || !m.Webpush.Notification.Renotify {
		t.Errorf("chat pushes share a tag per sender and renotify: %+v", m.Webpush.Notification)
	}
	if m.Android.Priority != "high" || m.Webpush.Headers["Urgency"] != "high" {
		t.Error("chat pushes are high priority")
	}
	if m.Data["link"] != "/chat?user=1" || m.Data["notification_id"] != n.ID.Hex() {
		t.Errorf("data %v", m.Data)
	}
	if m.APNS.Payload.Aps.Sound != "default" {
		t.Error("iOS sound")
	}
}

func offerNotification(u *user.User, job string, deadline time.Time) *notification.Notification {
	return &notification.Notification{
		ID: primitive.NewObjectID(), UserID: u.ID, Type: "instant_job_offer", Category: notification.CategoryJobs,
		Title: "New kaam for you", Message: "House cleaning, 1.2 km away, ₹149 an hour. Accept within 60 seconds.",
		Link:     "/instant-milega",
		Metadata: map[string]interface{}{"job_id": job, "skill": "house_cleaning", "offer_expires_at": deadline.Format(time.RFC3339)},
	}
}

// With ENABLE_INSTANT_OFFER_RING off (the default, for app builds without the offer handler) an
// offer is a normal alert, but still urgent, with the ids, and gone at the deadline
func TestBuildMessageInstantOfferRingOff(t *testing.T) {
	u := activeUser()
	s, _, _ := setup(u)
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	job := primitive.NewObjectID().Hex()
	m := s.buildMessage(offerNotification(u, job, now.Add(45*time.Second)), []string{tokA}, "en")
	if m.Notification == nil || m.Android.Notification == nil || m.Android.Notification.ChannelID != "instant_updates" {
		t.Fatal("ring off: the offer must be a normal alert on instant_updates")
	}
	if m.Data["job_id"] != job || m.Data["offer_expires_at"] == "" || m.Android.Priority != "high" {
		t.Fatalf("data %v, priority %s", m.Data, m.Android.Priority)
	}
	if *m.Android.TTL != 45*time.Second || m.APNS.Payload.Aps.CustomData["interruption-level"] != "time-sensitive" {
		t.Errorf("ttl %v, aps %+v", *m.Android.TTL, m.APNS.Payload.Aps)
	}
	if m.APNS.Payload.Aps.Alert != nil {
		t.Error("ring off: iOS uses the top-level notification, no second alert")
	}
}

func TestBuildMessageInstantOffer(t *testing.T) {
	u := activeUser()
	s, _, _ := setup(u)
	s.offerRing = true
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	job := primitive.NewObjectID().Hex()
	m := s.buildMessage(offerNotification(u, job, now.Add(45*time.Second)), []string{tokA}, "en")

	// The booking id and deadline travel with the push; other metadata doesn't
	if m.Data["job_id"] != job || m.Data["offer_expires_at"] == "" || m.Data["type"] != "instant_job_offer" {
		t.Fatalf("data %v", m.Data)
	}
	if _, ok := m.Data["skill"]; ok {
		t.Error("only the listed metadata goes into the push")
	}
	// Android: data only, so the app can ring full screen; the words are in data
	if m.Notification != nil || m.Android.Notification != nil {
		t.Error("an offer must be data-only on Android")
	}
	if m.Data["title"] != "New kaam for you" || !strings.HasPrefix(m.Data["body"], "House cleaning") {
		t.Errorf("title/body in data: %v", m.Data)
	}
	if m.Android.Priority != "high" || m.Webpush.Headers["Urgency"] != "high" {
		t.Error("offers are high priority")
	}
	// Delivery stops at the deadline
	if *m.Android.TTL != 45*time.Second || m.Webpush.Headers["TTL"] != "45" {
		t.Errorf("ttl android %v, web %s", *m.Android.TTL, m.Webpush.Headers["TTL"])
	}
	if m.APNS.Headers["apns-expiration"] != strconv.FormatInt(now.Add(45*time.Second).Unix(), 10) || m.APNS.Headers["apns-priority"] != "10" {
		t.Errorf("apns headers %v", m.APNS.Headers)
	}
	// iOS still shows an alert, marked time-sensitive
	aps := m.APNS.Payload.Aps
	if aps.Alert == nil || aps.Alert.Title != "New kaam for you" || aps.CustomData["interruption-level"] != "time-sensitive" {
		t.Errorf("aps %+v", aps)
	}
	// The website still gets its normal notification
	if m.Webpush.Notification == nil || m.Webpush.Notification.Title != "New kaam for you" {
		t.Error("web notification missing")
	}
}

func TestBuildMessageInstantUpdate(t *testing.T) {
	u := activeUser()
	s, _, _ := setup(u)
	job := primitive.NewObjectID().Hex()
	n := &notification.Notification{
		ID: primitive.NewObjectID(), UserID: u.ID, Type: "instant_job_claimed", Category: notification.CategoryJobs,
		Title: "A worker accepted your booking", Link: "/instant-milega",
		Metadata: map[string]interface{}{"job_id": job, "offer_expires_at": 5},
	}
	m := s.buildMessage(n, []string{tokA}, "en")
	if m.Data["job_id"] != job || m.Data["offer_expires_at"] != "" {
		t.Fatalf("data %v (only string values are copied)", m.Data)
	}
	if m.Notification == nil || m.Android.Notification == nil || m.Android.Notification.ChannelID != "instant_updates" {
		t.Error("booking updates are normal alerts on the instant_updates channel")
	}
	if m.Android.Priority != "high" || *m.Android.TTL != pushTTL || m.Webpush.Headers["TTL"] != "86400" {
		t.Errorf("priority %s, ttl %v, web ttl %s", m.Android.Priority, *m.Android.TTL, m.Webpush.Headers["TTL"])
	}
	if m.APNS.Payload.Aps.CustomData != nil {
		t.Error("only offers are time-sensitive")
	}
}

func TestBuildMessageOtherTypesUnchanged(t *testing.T) {
	u := activeUser()
	s, _, _ := setup(u)
	n := &notification.Notification{
		ID: primitive.NewObjectID(), UserID: u.ID, Type: "job_application", Category: notification.CategoryJobs,
		Title: "New applicant", Metadata: map[string]interface{}{"job_id": "abc"},
	}
	m := s.buildMessage(n, []string{tokA}, "en")
	if _, ok := m.Data["job_id"]; ok || len(m.Data) != 4 {
		t.Errorf("data %v", m.Data)
	}
	if m.Android.Priority != "normal" || m.Android.Notification.ChannelID != "" || m.Webpush.Headers["TTL"] != "86400" {
		t.Errorf("android %+v, web %v", m.Android, m.Webpush.Headers)
	}
}

func TestOfferTTL(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		deadline string
		want     time.Duration
	}{
		{now.Add(60 * time.Second).Format(time.RFC3339), 60 * time.Second},
		{now.Add(10 * time.Minute).Format(time.RFC3339), maxOfferTTL},
		{now.Add(-5 * time.Second).Format(time.RFC3339), 0},
		{"not a time", defaultOfferTTL},
		{"", defaultOfferTTL},
	}
	for _, c := range cases {
		if got := offerTTL(c.deadline, now); got != c.want {
			t.Errorf("offerTTL(%q) = %v, want %v", c.deadline, got, c.want)
		}
	}
}

func TestSafePath(t *testing.T) {
	actor := primitive.NewObjectID()
	cases := []struct {
		n    notification.Notification
		want string
	}{
		{notification.Notification{Link: "/jobs/123"}, "/jobs/123"},
		{notification.Notification{Link: ""}, "/notifications"},
		{notification.Notification{Link: "https://evil.example"}, "/notifications"},
		{notification.Notification{Link: "//evil.example/x"}, "/notifications"},
		{notification.Notification{Link: "/\\evil.example"}, "/notifications"},
		{notification.Notification{Link: "javascript:alert(1)"}, "/notifications"},
		{notification.Notification{Link: "/candidate/applications/42"}, "/applications/42"},
		{notification.Notification{Link: "/candidate/interview"}, "/interviews"},
		{notification.Notification{Link: "/candidate/profile"}, "/profile"},
		{notification.Notification{Type: "connection_accepted", ActorID: &actor, Link: "/network"}, "/profile/" + actor.Hex()},
	}
	for _, tc := range cases {
		if got := safePath(&tc.n); got != tc.want {
			t.Errorf("safePath(%q) = %q, want %q", tc.n.Link, got, tc.want)
		}
	}
}

func TestCredentials(t *testing.T) {
	// No key configured: push stays off without an error
	if c, err := newFCMClient(&config.Config{}); c != nil || err != nil {
		t.Fatalf("no key: got %v, %v", c, err)
	}
	raw := `{"type":"service_account","project_id":"other-project"}`
	b, err := loadCredentials(&config.Config{FirebaseCredentialsJSON: base64.StdEncoding.EncodeToString([]byte(raw))})
	if err != nil || string(b) != raw {
		t.Fatalf("base64 key: %q, %v", b, err)
	}
	if _, err := loadCredentials(&config.Config{FirebaseCredentialsJSON: "not-a-key%%"}); err == nil {
		t.Fatal("garbage must be rejected")
	}
	// A key for another Firebase project is refused before any network call
	_, err = newFCMClient(&config.Config{FirebaseProjectID: "kaammilega-7a667", FirebaseCredentialsJSON: raw})
	if err == nil || !strings.Contains(err.Error(), "expected") {
		t.Fatalf("wrong project: %v", err)
	}
	if _, err := newFCMClient(&config.Config{FirebaseCredentialsJSON: `{"type":"authorized_user"}`}); err == nil {
		t.Fatal("non service-account key must be rejected")
	}
}

func TestSendTest(t *testing.T) {
	u := activeUser()
	u.Settings.PushNotifications = false // an explicit test ignores the account switch
	s, repo, fcm := setup(u)
	repo.tokens[tokA] = Token{UserID: u.ID, Token: tokA, SessionVersion: 3}
	repo.tokens[tokB] = Token{UserID: u.ID, Token: tokB, SessionVersion: 2} // old session

	res, err := s.SendTest(context.Background(), u.ID.Hex())
	if err != nil {
		t.Fatal(err)
	}
	if res.Devices != 1 || res.Sent != 1 || len(fcm.calls) != 1 {
		t.Fatalf("result %+v, calls %d", res, len(fcm.calls))
	}
	if _, err := s.SendTest(context.Background(), u.ID.Hex()); !errors.Is(err, ErrTestTooSoon) {
		t.Fatalf("second test within 30s: %v", err)
	}

	off := &Service{repo: repo, users: fakeUsers{u.ID.Hex(): u}, now: time.Now}
	if _, err := off.SendTest(context.Background(), u.ID.Hex()); !errors.Is(err, ErrPushDisabled) {
		t.Fatalf("without credentials: %v", err)
	}
}

func TestBuildMessageHTTPFrontendOmitsFCMLink(t *testing.T) {
	u := activeUser()
	s, _, _ := setup(u)
	s.frontendURL = "http://localhost:3000"
	n := &notification.Notification{ID: primitive.NewObjectID(), UserID: u.ID, Title: "Hi", Link: "/jobs"}
	m := s.buildMessage(n, []string{tokA}, "en")
	if m.Webpush.FCMOptions != nil {
		t.Fatal("FCM rejects http links; the service worker opens data.link instead")
	}
	if m.Data["link"] != "/jobs" {
		t.Fatalf("data link %q", m.Data["link"])
	}
}

// A photos push carries the screen to open, so tapping it lands on the booking's photos
func TestBuildMessageInstantPhotosScreen(t *testing.T) {
	u := activeUser()
	s, _, _ := setup(u)
	job := primitive.NewObjectID().Hex()
	n := &notification.Notification{
		ID: primitive.NewObjectID(), UserID: u.ID, Type: "instant_job_photos_added", Category: notification.CategoryJobs,
		Title: "New photos of your booking", Link: "/instant-milega",
		Metadata: map[string]interface{}{"job_id": job, "screen": "booking_photos", "photo_count": 3},
	}
	m := s.buildMessage(n, []string{tokA}, "en")
	if m.Data["job_id"] != job || m.Data["screen"] != "booking_photos" {
		t.Fatalf("data %v", m.Data)
	}
}

func (f *fakeFCM) Send(_ context.Context, m *messaging.Message) (string, error) {
	f.single = append(f.single, m)
	return "id", f.fail
}

func (f *fakeRepo) SaveLiveToken(_ context.Context, t LiveToken) error {
	f.live = append(f.live, t)
	return nil
}
func (f *fakeRepo) LiveTokens(_ context.Context, jobID primitive.ObjectID) ([]LiveToken, error) {
	var out []LiveToken
	for _, t := range f.live {
		if t.JobID == jobID {
			out = append(out, t)
		}
	}
	return out, nil
}
func (f *fakeRepo) DeleteLiveTokens(_ context.Context, jobID primitive.ObjectID) error {
	var keep []LiveToken
	for _, t := range f.live {
		if t.JobID != jobID {
			keep = append(keep, t)
		}
	}
	f.live = keep
	return nil
}
