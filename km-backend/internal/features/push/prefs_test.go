package push

import (
	"context"
	"testing"
	"time"

	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

var ist = time.FixedZone("IST", 5*3600+1800)

func off() *bool { f := false; return &f }
func on() *bool  { t := true; return &t }

func TestPrefCategory(t *testing.T) {
	cases := map[string]string{
		"instant_job_claimed":        PrefBookings,
		"instant_job_offer":          PrefBookings,
		"instant_job_sos_received":   PrefBookings,
		"instant_group_search_ended": PrefBookings,
		"instant_pass_activated":     PrefBookings,
		"account":                    PrefBookings,
		"instant_job_nearby":         PrefJobAlerts,
		"job_alert":                  PrefJobAlerts,
		"application_status":         PrefJobAlerts,
		"chat_message":               PrefChat,
		"connection_request":         PrefChat,
		"referral":                   PrefPromotions,
		"something_new":              PrefJobAlerts,
	}
	for typ, want := range cases {
		if got := prefCategory(typ); got != want {
			t.Errorf("%s: %s, want %s", typ, got, want)
		}
	}
}

func TestQuietHours(t *testing.T) {
	cases := map[string]bool{"21:59": false, "22:00": true, "23:30": true, "03:00": true, "06:59": true, "07:00": false, "12:00": false}
	for hm, want := range cases {
		at, _ := time.ParseInLocation("15:04", hm, ist)
		at = time.Date(2026, 12, 14, at.Hour(), at.Minute(), 0, 0, ist).UTC() // server clocks run in UTC
		if got := inQuietHours(at); got != want {
			t.Errorf("%s IST: quiet %v, want %v", hm, got, want)
		}
	}
}

func TestDeliverHonoursPreferences(t *testing.T) {
	night := time.Date(2026, 12, 14, 23, 0, 0, 0, ist)
	noon := time.Date(2026, 12, 14, 12, 0, 0, 0, ist)
	cases := []struct {
		name   string
		typ    string
		legacy bool
		prefs  *Preferences
		at     time.Time
		sends  bool
	}{
		{"old account without preferences gets everything", notification.TypeChatMessage, true, nil, noon, true},
		{"old switch off still lets bookings through", "instant_job_claimed", false, nil, noon, true},
		{"old switch off holds chat", notification.TypeChatMessage, false, nil, noon, false},
		{"chat switched off", notification.TypeChatMessage, true, &Preferences{Chat: off()}, noon, false},
		{"job alerts on while chat off", notification.TypeJobAlert, true, &Preferences{Chat: off()}, noon, true},
		{"bookings can't be switched off", "instant_job_offer", true, &Preferences{JobAlerts: off(), Chat: off(), Promotions: off()}, noon, true},
		{"quiet hours hold chat at night", notification.TypeChatMessage, true, &Preferences{QuietHours: true}, night, false},
		{"quiet hours never hold a booking", "instant_job_arrived", true, &Preferences{QuietHours: true}, night, true},
		{"quiet hours end in the morning", notification.TypeChatMessage, true, &Preferences{QuietHours: true}, noon, true},
		{"quiet hours off by default", notification.TypeChatMessage, true, &Preferences{Chat: on()}, night, true},
		{"website switch back on after all rows off", notification.TypeChatMessage, true, &Preferences{JobAlerts: off(), Chat: off(), Promotions: off()}, noon, true},
	}
	for _, tc := range cases {
		u := activeUser()
		u.Settings.PushNotifications = tc.legacy
		s, repo, fcm := setup(u)
		at := tc.at
		s.now = func() time.Time { return at }
		repo.tokens[tokA] = Token{UserID: u.ID, Token: tokA, SessionVersion: 3}
		if tc.prefs != nil {
			repo.prefs[u.ID] = *tc.prefs
		}
		n := &notification.Notification{ID: primitive.NewObjectID(), UserID: u.ID, Type: tc.typ, Title: "Hi", Message: "There"}
		if err := s.deliver(context.Background(), n); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if (len(fcm.calls) == 1) != tc.sends {
			t.Errorf("%s: sent=%v, want %v", tc.name, len(fcm.calls) == 1, tc.sends)
		}
	}
}

func TestPreferencesEndpointsKeepOldSwitchInStep(t *testing.T) {
	u := activeUser()
	s, repo, _ := setup(u)
	ctx := context.Background()

	got, err := s.GetPreferences(ctx, u.ID.Hex())
	if err != nil {
		t.Fatal(err)
	}
	if !got.Bookings || !got.JobAlerts || !got.Chat || !got.Promotions || got.QuietHours.Enabled {
		t.Errorf("defaults %+v", got)
	}
	if got.QuietHours.Start != "22:00" || got.QuietHours.End != "07:00" {
		t.Errorf("quiet hours window %+v", got.QuietHours)
	}

	// Switching everything optional off turns the old switch off too (only bookings remain)
	got, err = s.UpdatePreferences(ctx, u.ID.Hex(), UpdatePreferencesRequest{JobAlerts: off(), Chat: off(), Promotions: off(), QuietHours: on()})
	if err != nil {
		t.Fatal(err)
	}
	if got.JobAlerts || got.Chat || got.Promotions || !got.QuietHours.Enabled || got.PushNotifications {
		t.Errorf("after switching off %+v", got)
	}
	if repo.legacy[u.ID] == nil || *repo.legacy[u.ID] {
		t.Error("old push_notifications should now be off")
	}

	// Turning chat back on turns the old switch back on; untouched fields stay as they were
	u.Settings.PushNotifications = false
	got, _ = s.UpdatePreferences(ctx, u.ID.Hex(), UpdatePreferencesRequest{Chat: on()})
	if !got.Chat || got.JobAlerts || !got.QuietHours.Enabled || !got.PushNotifications || !*repo.legacy[u.ID] {
		t.Errorf("after chat on %+v", got)
	}

	// The website's old switch turned off shows every optional category off
	u.Settings.PushNotifications = false
	got, _ = s.GetPreferences(ctx, u.ID.Hex())
	if got.Chat || !got.Bookings {
		t.Errorf("old switch off: %+v", got)
	}
}

