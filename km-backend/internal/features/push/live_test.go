package push

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestLiveThrottle(t *testing.T) {
	var th liveThrottle
	job := primitive.NewObjectID()
	t0 := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

	if ok, _ := th.allow(job, "on_the_way", false, t0); !ok {
		t.Fatal("the first update always goes")
	}
	if ok, _ := th.allow(job, "on_the_way", false, t0.Add(30*time.Second)); ok {
		t.Error("an ETA-only update within a minute is held")
	}
	if ok, changed := th.allow(job, "on_the_way", false, t0.Add(61*time.Second)); !ok || changed {
		t.Errorf("an ETA-only update after a minute goes (ok %v, status changed %v)", ok, changed)
	}
	if ok, changed := th.allow(job, "arrived", false, t0.Add(62*time.Second)); !ok || !changed {
		t.Error("a new status always goes at once")
	}
	if ok, _ := th.allow(job, "finished", true, t0.Add(63*time.Second)); !ok {
		t.Error("the end always goes")
	}
	if ok, _ := th.allow(job, "on_the_way", false, t0.Add(64*time.Second)); !ok {
		t.Error("after the end the job is forgotten")
	}
	if ok, _ := th.allow(primitive.NewObjectID(), "on_the_way", false, t0.Add(65*time.Second)); !ok {
		t.Error("jobs are throttled separately")
	}
}

func liveUpdate(status string, end bool) notification.LiveUpdate {
	return notification.LiveUpdate{
		JobID: primitive.NewObjectID(), HirerID: primitive.NewObjectID(), Status: status, EtaMinutes: 6,
		WorkerFirstName: "Ravi", WorkerPhoto: "https://cdn.kaammilega.com/u/ravi.jpg", End: end,
	}
}

func TestLiveActivityMessage(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	u := liveUpdate("on_the_way", false)
	m := liveActivityMessage(u, LiveToken{ActivityToken: "act-token", DeviceToken: "fcm-token"}, true, now)
	if m.Token != "fcm-token" || m.APNS.LiveActivityToken != "act-token" {
		t.Errorf("tokens %q %q", m.Token, m.APNS.LiveActivityToken)
	}
	if m.APNS.Headers["apns-push-type"] != "liveactivity" || m.APNS.Headers["apns-priority"] != "10" {
		t.Errorf("headers %v", m.APNS.Headers)
	}
	aps := apsOf(t, m.APNS.Payload)
	if aps["event"] != "update" || aps["timestamp"] != float64(now.Unix()) {
		t.Errorf("aps %v", aps)
	}
	cs, _ := aps["content-state"].(map[string]interface{})
	if cs["status"] != "on_the_way" || cs["etaMinutes"] != float64(6) || cs["workerFirstName"] != "Ravi" ||
		cs["workerPhoto"] != u.WorkerPhoto || cs["step"] != float64(1) || cs["steps"] != float64(4) {
		t.Errorf("content-state %v", cs)
	}
	// ETA-only refreshes use the low priority Apple budgets for frequent updates
	if m := liveActivityMessage(u, LiveToken{ActivityToken: "a", DeviceToken: "d"}, false, now); m.APNS.Headers["apns-priority"] != "5" {
		t.Errorf("eta-only priority %q", m.APNS.Headers["apns-priority"])
	}
	// The end: the activity shows the final state for a while, then goes
	end := apsOf(t, liveActivityMessage(liveUpdate("finished", true), LiveToken{ActivityToken: "a", DeviceToken: "d"}, true, now).APNS.Payload)
	if end["event"] != "end" || end["dismissal-date"] != float64(now.Add(liveDismissAfter).Unix()) {
		t.Errorf("end aps %v", end)
	}
}

func apsOf(t *testing.T, p interface{}) map[string]interface{} {
	t.Helper()
	b, err := json.Marshal(p)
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

func TestLiveUpdateGoesToAndroidAndLiveActivities(t *testing.T) {
	u := activeUser()
	s, repo, fcm := setup(u)
	repo.tokens[tokA] = Token{UserID: u.ID, Token: tokA, Platform: PlatformAndroid, SessionVersion: 3}
	repo.tokens[tokB] = Token{UserID: u.ID, Token: tokB, Platform: PlatformWeb, SessionVersion: 3}
	upd := liveUpdate("arriving", false)
	upd.HirerID = u.ID
	repo.live = []LiveToken{{JobID: upd.JobID, UserID: u.ID, ActivityToken: "act", DeviceToken: "ios-fcm"}}

	// Switch off (the default): Live Activities only, nothing to Android
	if err := s.deliverLive(context.Background(), upd, true); err != nil {
		t.Fatal(err)
	}
	if len(fcm.calls) != 0 || len(fcm.single) != 1 {
		t.Fatalf("switch off: android sends %d, live activity sends %d", len(fcm.calls), len(fcm.single))
	}
	fcm.single = nil

	s.liveAndroid = true
	if err := s.deliverLive(context.Background(), upd, true); err != nil {
		t.Fatal(err)
	}
	// Android: data only (the app draws its ongoing notification); never the web
	if len(fcm.calls) != 1 {
		t.Fatalf("multicast calls %d", len(fcm.calls))
	}
	a := fcm.calls[0]
	if len(a.Tokens) != 1 || a.Tokens[0] != tokA || a.Notification != nil || a.Android.Notification != nil {
		t.Errorf("android live update must be data-only to android tokens: %+v", a)
	}
	if a.Data["type"] != "instant_live_update" || a.Data["status"] != "arriving" || a.Data["eta_minutes"] != "6" ||
		a.Data["worker_first_name"] != "Ravi" || a.Data["step"] != "1" || a.Data["event"] != "update" || a.Data["job_id"] != upd.JobID.Hex() {
		t.Errorf("android data %v", a.Data)
	}
	// iOS: one live activity message per registered activity
	if len(fcm.single) != 1 || fcm.single[0].APNS.LiveActivityToken != "act" {
		t.Errorf("live activity sends %d", len(fcm.single))
	}
}
