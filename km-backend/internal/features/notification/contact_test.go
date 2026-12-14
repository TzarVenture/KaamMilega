package notification

import (
	"strings"
	"testing"

	"km-backend/internal/config"
)

// Emails show the configured support and info addresses, never a hard-coded one
func TestEmailsShowConfiguredContacts(t *testing.T) {
	var sent []string
	sendRaw = func(_ *config.Config, _, _, body string) error {
		sent = append(sent, body)
		return nil
	}
	defer func() { sendRaw = dialAndSend }()
	m := NewMailer(&config.Config{SMTPUsername: "u", SMTPPassword: "p", SupportEmail: "help@example.com", InfoEmail: "hello@example.com"}).(*smtpMailer)

	_ = m.SendTransactionReceipt(TransactionReceiptParams{ToEmail: "a@example.com", TransactionType: "Top-up", Amount: 100})
	_ = m.SendAccountNotice(AccountNoticeParams{ToEmail: "a@example.com", Kind: AccountNoticeSuspended, Reason: "spam"})
	_ = m.SendEmailOTP(EmailOTPParams{ToEmail: "a@example.com", Code: "123456"})
	if len(sent) != 3 {
		t.Fatalf("sent %d emails", len(sent))
	}
	for i, body := range sent {
		if strings.Contains(body, "support@kaammilega.com") {
			t.Errorf("email %d still has the hard-coded support address", i)
		}
		if !strings.Contains(body, "help@example.com") || !strings.Contains(body, "hello@example.com") {
			t.Errorf("email %d is missing the support or info address in its footer", i)
		}
	}
	if !strings.Contains(sent[2], "never ask for this code") {
		t.Error("the code email has no warning against sending the code to anyone")
	}
}

// The team's payout alert has no "Need help?" footer meant for users
func TestPayoutAlertHasNoUserFooter(t *testing.T) {
	var sent []string
	sendRaw = func(_ *config.Config, _, _, body string) error {
		sent = append(sent, body)
		return nil
	}
	defer func() { sendRaw = dialAndSend }()
	m := NewMailer(&config.Config{SMTPUsername: "u", SMTPPassword: "p"}).(*smtpMailer)
	_ = m.SendWithdrawalRequest(WithdrawalRequestParams{AdminEmail: "billing@example.com", ExpertEmail: "w@example.com", Amount: 100})
	if len(sent) != 2 || strings.Contains(sent[0], "Need help?") || !strings.Contains(sent[1], "Need help?") {
		t.Fatalf("footers wrong in %d emails", len(sent))
	}
}
