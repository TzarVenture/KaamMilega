package push

import (
	"context"
	"strings"
	"time"

	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Push preference categories. Bookings is always on: booking updates, kaam offers for online
// workers, safety (SOS) and account alerts. The other three can be switched off.
const (
	PrefBookings   = "bookings"
	PrefJobAlerts  = "job_alerts"
	PrefChat       = "chat"
	PrefPromotions = "promotions"
)

// Quiet hours (when switched on) hold every category except bookings from 10 pm to 7 am India
// time. A held push is not sent; the notification is still in the in-app list.
const (
	quietStartHour = 22
	quietEndHour   = 7
)

// india is fixed (no tzdata needed in the container; India has no daylight saving)
var india = time.FixedZone("IST", 5*3600+1800)

// Preferences is a member's push choices, kept in their own collection so the website's
// whole-settings save never wipes them. A missing field means on (accounts from before this).
type Preferences struct {
	UserID     primitive.ObjectID `bson:"_id"`
	JobAlerts  *bool              `bson:"job_alerts,omitempty"`
	Chat       *bool              `bson:"chat,omitempty"`
	Promotions *bool              `bson:"promotions,omitempty"`
	QuietHours bool               `bson:"quiet_hours"`
	UpdatedAt  time.Time          `bson:"updated_at"`
}

// QuietHoursView describes the quiet hours window for the settings screen
type QuietHoursView struct {
	Enabled  bool   `json:"enabled"`
	Start    string `json:"start"`
	End      string `json:"end"`
	TimeZone string `json:"time_zone"`
}

// PreferencesView is GET/PUT /api/settings/push. push_notifications is the old single switch the
// website still shows: it is on while any optional category is on.
type PreferencesView struct {
	PushNotifications bool           `json:"push_notifications"`
	Bookings          bool           `json:"bookings"` // always true; shown locked
	JobAlerts         bool           `json:"job_alerts"`
	Chat              bool           `json:"chat"`
	Promotions        bool           `json:"promotions"`
	QuietHours        QuietHoursView `json:"quiet_hours"`
}

// UpdatePreferencesRequest changes only the fields sent
type UpdatePreferencesRequest struct {
	JobAlerts  *bool `json:"job_alerts"`
	Chat       *bool `json:"chat"`
	Promotions *bool `json:"promotions"`
	QuietHours *bool `json:"quiet_hours"`
}

// prefCategory sorts a notification type into a preference category
func prefCategory(typ string) string {
	switch typ {
	case "instant_job_nearby", notification.TypeJobAlert, notification.TypeApplicationReceived,
		notification.TypeApplicationStatus, notification.TypeInterviewScheduled, notification.TypeReminder,
		notification.TypeExpertApplication:
		return PrefJobAlerts
	case notification.TypeChatMessage, notification.TypeConnectionRequest, notification.TypeConnectionAccepted,
		notification.TypeFeedComment, notification.TypeFeedReaction, notification.TypeSkillEndorsement:
		return PrefChat
	case notification.TypeReferral:
		return PrefPromotions
	case notification.TypeAccount, notification.TypeSystemAlert, notification.TypePoliceVerification,
		notification.TypeCertificateReview, notification.TypeRecruiterPlan, notification.TypeRecruiterAd, "push_test":
		return PrefBookings
	}
	if strings.HasPrefix(typ, "instant_") {
		return PrefBookings
	}
	return PrefJobAlerts
}

func inQuietHours(t time.Time) bool {
	h := t.In(india).Hour()
	return h >= quietStartHour || h < quietEndHour
}

func isOn(b *bool) bool { return b == nil || *b }

// categoryOn: the old switch off leaves only bookings; otherwise the category's own switch
func categoryOn(cat string, legacy bool, p *Preferences) bool {
	if cat == PrefBookings {
		return true
	}
	if !legacy {
		return false
	}
	// Every optional row off is how the old switch reads "off". The switch on again (the website)
	// with nothing stored on means the member wants pushes back: all rows on.
	if p == nil || (!isOn(p.JobAlerts) && !isOn(p.Chat) && !isOn(p.Promotions)) {
		return true
	}
	switch cat {
	case PrefJobAlerts:
		return isOn(p.JobAlerts)
	case PrefChat:
		return isOn(p.Chat)
	case PrefPromotions:
		return isOn(p.Promotions)
	}
	return true
}

// allowPush decides whether a notification of typ goes out as a push now
func allowPush(typ string, legacy bool, p *Preferences, now time.Time) bool {
	cat := prefCategory(typ)
	if !categoryOn(cat, legacy, p) {
		return false
	}
	return cat == PrefBookings || p == nil || !p.QuietHours || !inQuietHours(now)
}

func view(legacy bool, p *Preferences) *PreferencesView {
	v := &PreferencesView{
		PushNotifications: legacy,
		Bookings:          true,
		JobAlerts:         categoryOn(PrefJobAlerts, legacy, p),
		Chat:              categoryOn(PrefChat, legacy, p),
		Promotions:        categoryOn(PrefPromotions, legacy, p),
		QuietHours:        QuietHoursView{Start: "22:00", End: "07:00", TimeZone: "Asia/Kolkata"},
	}
	if p != nil {
		v.QuietHours.Enabled = p.QuietHours
	}
	return v
}

// GetPreferences is the member's push settings screen
func (s *Service) GetPreferences(ctx context.Context, userID string) (*PreferencesView, error) {
	u, err := s.users.FindUserByID(ctx, userID)
	if err != nil || u == nil {
		return nil, ErrUnknownUser
	}
	p, err := s.repo.GetPrefs(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	return view(u.Settings.PushNotifications, p), nil
}

// UpdatePreferences saves the fields sent. What the member sees on screen becomes the stored
// choice, then the old switch is set on when any optional category is on (off leaves bookings).
func (s *Service) UpdatePreferences(ctx context.Context, userID string, req UpdatePreferencesRequest) (*PreferencesView, error) {
	u, err := s.users.FindUserByID(ctx, userID)
	if err != nil || u == nil {
		return nil, ErrUnknownUser
	}
	stored, err := s.repo.GetPrefs(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	current := view(u.Settings.PushNotifications, stored)
	set := func(cur bool, v *bool) *bool {
		if v != nil {
			cur = *v
		}
		return &cur
	}
	p := &Preferences{
		UserID:     u.ID,
		JobAlerts:  set(current.JobAlerts, req.JobAlerts),
		Chat:       set(current.Chat, req.Chat),
		Promotions: set(current.Promotions, req.Promotions),
		QuietHours: *set(current.QuietHours.Enabled, req.QuietHours),
		UpdatedAt:  s.now(),
	}
	legacy := *p.JobAlerts || *p.Chat || *p.Promotions
	if err := s.repo.SavePrefs(ctx, p, legacy); err != nil {
		return nil, err
	}
	return view(legacy, p), nil
}
