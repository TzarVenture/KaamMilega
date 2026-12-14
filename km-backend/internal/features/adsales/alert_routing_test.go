package adsales

import (
	"context"
	"testing"

	"km-backend/internal/config"
	"km-backend/internal/features/notification"
	"km-backend/internal/features/user"
)

type leadMailer struct {
	notification.Mailer
	to []string
}

func (m *leadMailer) SendRaw(to, _, _ string) error { m.to = append(m.to, to); return nil }

type noUsers struct{ Users }

func (noUsers) FindUserByID(context.Context, string) (*user.User, error) { return nil, nil }

// A paid ad (a sales lead) goes to the ads team (ads@), not to no-reply@
func TestAdLeadsGoToAds(t *testing.T) {
	m := &leadMailer{}
	s := &service{users: noUsers{}, mailer: m, cfg: &config.Config{SMTPFromEmail: "no-reply@kaammilega.com", AdsEmail: "ads@example.com"}}
	ad := &Ad{ID: "a1"}
	ad.Advertiser = "Acme"
	s.alertAdmin(ad, false)
	if len(m.to) != 1 || m.to[0] != "ads@example.com" {
		t.Fatalf("lead went to %v", m.to)
	}
}
