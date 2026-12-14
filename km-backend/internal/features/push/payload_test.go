package push

import (
	"encoding/json"
	"testing"
	"time"

	"km-backend/internal/features/notification"

	"firebase.google.com/go/v4/messaging"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// instantNote is a booking notification as the booking code creates it (InstantRequest)
func instantNote(key string, args map[string]string, meta map[string]interface{}) *notification.Notification {
	req := notification.InstantRequest(key, args, notification.CreateNotificationRequest{Metadata: meta, Link: "/instant-milega"})
	return &notification.Notification{
		ID: primitive.NewObjectID(), UserID: primitive.NewObjectID(), Type: req.Type, Category: req.Category,
		Title: req.Title, Message: req.Message, Link: req.Link, Metadata: req.Metadata,
	}
}

// apsJSON is the aps dictionary exactly as FCM sends it to Apple
func apsJSON(t *testing.T, m *messaging.MulticastMessage) map[string]interface{} {
	t.Helper()
	b, err := json.Marshal(m.APNS.Payload)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Aps map[string]interface{} `json:"aps"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out.Aps
}

func TestBookingPushesShareOneNotificationPerBooking(t *testing.T) {
	s, _, _ := setup(activeUser())
	job := primitive.NewObjectID().Hex()
	want := "km-job-" + job
	for _, key := range []string{"claimed_eta", "arriving", "arrived", "started", "finished_rate"} {
		m := s.buildMessage(instantNote(key, map[string]string{"name": "Ravi"}, map[string]interface{}{"job_id": job}), []string{tokA}, "en")
		if m.Android.Notification.Tag != want || m.Webpush.Notification.Tag != want {
			t.Errorf("%s: android tag %q web tag %q", key, m.Android.Notification.Tag, m.Webpush.Notification.Tag)
		}
		if m.APNS.Headers["apns-collapse-id"] != want || m.APNS.Payload.Aps.ThreadID != want {
			t.Errorf("%s: apns collapse %q thread %q", key, m.APNS.Headers["apns-collapse-id"], m.APNS.Payload.Aps.ThreadID)
		}
		if m.Android.Priority != "high" || m.APNS.Headers["apns-priority"] != "10" {
			t.Errorf("%s: booking updates are urgent", key)
		}
	}
}

func TestOfferKeepsItsOwnTag(t *testing.T) {
	s, _, _ := setup(activeUser())
	job := primitive.NewObjectID().Hex()
	m := s.buildMessage(instantNote("offer", nil, map[string]interface{}{"job_id": job}), []string{tokA}, "en")
	if m.Android.Notification.Tag != "km-offer-"+job || m.APNS.Headers["apns-collapse-id"] != "km-offer-"+job {
		t.Errorf("offer tag %q", m.Android.Notification.Tag)
	}
	// A withdrawn offer replaces the ringing one
	w := s.buildMessage(instantNote("offer_withdrawn", nil, map[string]interface{}{"job_id": job}), []string{tokA}, "en")
	if w.Android.Notification.Tag != "km-offer-"+job {
		t.Errorf("withdrawn offer tag %q", w.Android.Notification.Tag)
	}
}

func TestGroupPushIsUrgentAndCarriesGroupID(t *testing.T) {
	s, _, _ := setup(activeUser())
	group := primitive.NewObjectID().Hex()
	m := s.buildMessage(instantNote("group_partial", map[string]string{"found": "2", "wanted": "3"}, map[string]interface{}{"group_id": group}), []string{tokA}, "en")
	if m.Data["group_id"] != group || m.Android.Notification.Tag != "km-group-"+group {
		t.Errorf("data %v tag %q", m.Data, m.Android.Notification.Tag)
	}
	if m.Android.Priority != "high" || m.Android.Notification.ChannelID != "instant_updates" {
		t.Errorf("group push priority %q channel %q", m.Android.Priority, m.Android.Notification.ChannelID)
	}
	if m.Data["screen"] != "group" {
		t.Errorf("screen %q", m.Data["screen"])
	}
}

func TestTimeSensitiveIsInsideTheApsDictionary(t *testing.T) {
	s, _, _ := setup(activeUser())
	job := map[string]interface{}{"job_id": primitive.NewObjectID().Hex()}
	for key, want := range map[string]bool{"offer": true, "arriving": true, "arrived": true, "sos_received": true, "started": false, "paid": false} {
		aps := apsJSON(t, s.buildMessage(instantNote(key, nil, job), []string{tokA}, "en"))
		got := aps["interruption-level"] == "time-sensitive"
		if got != want {
			t.Errorf("%s: time-sensitive %v, want %v (aps %v)", key, got, want, aps)
		}
	}
}

func TestWorkerPhotoIsAttached(t *testing.T) {
	s, _, _ := setup(activeUser())
	photo := "https://cdn.kaammilega.com/u/ravi.jpg"
	m := s.buildMessage(instantNote("claimed_eta", map[string]string{"name": "Ravi"}, map[string]interface{}{"job_id": "j1", "image": photo}), []string{tokA}, "en")
	if m.Data["name"] != "Ravi" {
		t.Errorf("the first name goes in data for the letter avatar, got %q", m.Data["name"])
	}
	if m.Data["image"] != photo || m.Android.Notification.ImageURL != photo || m.Webpush.Notification.Image != photo {
		t.Errorf("image not on android/web/data: %v", m.Data)
	}
	if m.APNS.FCMOptions == nil || m.APNS.FCMOptions.ImageURL != photo || apsJSON(t, m)["mutable-content"] != float64(1) {
		t.Error("iOS needs the image url and mutable-content")
	}
	// Only public https links are sent
	m = s.buildMessage(instantNote("claimed_eta", nil, map[string]interface{}{"job_id": "j1", "image": "/uploads/x.jpg"}), []string{tokA}, "en")
	if _, ok := m.Data["image"]; ok || m.Android.Notification.ImageURL != "" {
		t.Error("a relative image link must be dropped")
	}
}

func TestActionButtonsAndScreen(t *testing.T) {
	s, _, _ := setup(activeUser())
	job := map[string]interface{}{"job_id": "j1"}
	cases := map[string][2]string{
		"claimed_eta":   {"BOOKING_LIVE", "booking"},
		"finished_rate": {"RATE_WORKER", "rate"},
		"offer":         {"OFFER", "offer"},
		"paid":          {"", "wallet"},
	}
	for key, want := range cases {
		m := s.buildMessage(instantNote(key, nil, job), []string{tokA}, "en")
		if m.Data["action_category"] != want[0] || m.APNS.Payload.Aps.Category != want[0] {
			t.Errorf("%s: action data %q aps %q", key, m.Data["action_category"], m.APNS.Payload.Aps.Category)
		}
		if m.Android.Notification != nil && m.Android.Notification.ClickAction != "" {
			t.Errorf("%s: no click_action until the app has intent filters, got %q", key, m.Android.Notification.ClickAction)
		}
		if m.Data["screen"] != want[1] || m.Data["msg"] != key {
			t.Errorf("%s: screen %q msg %q", key, m.Data["screen"], m.Data["msg"])
		}
	}
	// A screen the booking code set itself wins
	m := s.buildMessage(instantNote("started", nil, map[string]interface{}{"job_id": "j1", "screen": "booking_photos"}), []string{tokA}, "en")
	if m.Data["screen"] != "booking_photos" {
		t.Errorf("screen %q", m.Data["screen"])
	}
}

func TestPushIsWordedInTheMembersLanguage(t *testing.T) {
	s, _, _ := setup(activeUser())
	n := instantNote("started", map[string]string{"name": "Ravi", "skill": "Plumber"}, map[string]interface{}{"job_id": "j1"})
	hi := s.buildMessage(n, []string{tokA}, "hi")
	if hi.Notification.Title != "बुकिंग शुरू हुई" || hi.Notification.Body != "Ravi ने आपकी Plumber बुकिंग शुरू कर दी है। बिलिंग शुरू हो गई है।" {
		t.Errorf("hi %q / %q", hi.Notification.Title, hi.Notification.Body)
	}
	if hi.Webpush.Notification.Title != "बुकिंग शुरू हुई" {
		t.Error("web title not translated")
	}
	gu := s.buildMessage(n, []string{tokA}, "gu")
	if gu.Notification.Title != "Booking started" {
		t.Errorf("other languages get English, got %q", gu.Notification.Title)
	}
	// The offer drawn by the app on Android reads its words from data
	s.offerRing = true
	s.now = func() time.Time { return time.Now() }
	o := s.buildMessage(instantNote("offer", map[string]string{"skill": "Cook", "km": "1.2", "rate": "₹149"}, map[string]interface{}{"job_id": "j1"}), []string{tokA}, "hi")
	if o.Data["title"] != "आपके लिए नया काम" {
		t.Errorf("offer data title %q", o.Data["title"])
	}
}
