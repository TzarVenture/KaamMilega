package wallet

import (
	"context"
	"testing"

	"km-backend/internal/config"
	"km-backend/internal/features/notification"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// routeMailer keeps who each email went to
type routeMailer struct {
	notification.Mailer
	to []string
}

func (m *routeMailer) SendRaw(to, _, _ string) error { m.to = append(m.to, to); return nil }
func (m *routeMailer) SendWithdrawalRequest(p notification.WithdrawalRequestParams) error {
	m.to = append(m.to, p.AdminEmail)
	return nil
}

type contactRepo struct{ WalletRepository }

func (contactRepo) GetUserContact(context.Context, primitive.ObjectID) (string, string, error) {
	return "ramesh@example.com", "Ramesh", nil
}

// Withdrawal and top-up refund requests go to the accounts team (billing@), not to no-reply@
func TestMoneyRequestsGoToBilling(t *testing.T) {
	m := &routeMailer{}
	s := &WalletServiceImpl{repo: contactRepo{}, mailer: m, cfg: &config.Config{SMTPFromEmail: "no-reply@kaammilega.com", BillingEmail: "billing@example.com"}}

	s.afterWithdrawalRequested(&Withdrawal{UserID: primitive.NewObjectID(), Amount: 500, PayoutMethod: "upi"}, 0)
	s.alertAdminOfTopupRefund(&TopupRefund{ID: primitive.NewObjectID(), UserID: primitive.NewObjectID(), AmountPaise: 10000})

	if len(m.to) != 2 || m.to[0] != "billing@example.com" || m.to[1] != "billing@example.com" {
		t.Fatalf("alerts went to %v", m.to)
	}
}
