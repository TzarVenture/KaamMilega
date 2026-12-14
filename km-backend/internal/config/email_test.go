package config

import (
	"os"
	"testing"
)

// unsetEnv removes a setting for the test (t.Setenv before it puts the old value back after)
func unsetEnv(t *testing.T, k string) {
	t.Helper()
	if err := os.Unsetenv(k); err != nil {
		t.Fatal(err)
	}
}

// clearEmailEnv sets every email setting to "unset" for one test
func clearEmailEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"SMTP_FROM_EMAIL", "SMTP_FROM_NAME", "SMTP_REPLY_TO", "SUPPORT_EMAIL", "INFO_EMAIL",
		"BILLING_EMAIL", "SAFETY_EMAIL", "SUPPORT_ALERT_EMAIL", "ADS_EMAIL"} {
		t.Setenv(k, "")
		unsetEnv(t, k)
	}
}

// With nothing set, every address has a working company default
func TestEmailAddressDefaults(t *testing.T) {
	clearEmailEnv(t)
	c, _ := LoadConfig()
	want := map[string]string{
		"from":     "no-reply@kaammilega.com",
		"fromName": "Kaam Milega",
		"replyTo":  "support@kaammilega.com",
		"support":  "support@kaammilega.com",
		"info":     "info@kaammilega.com",
		"billing":  "support@kaammilega.com",
		"safety":   "support@kaammilega.com",
		"ads":      "info@kaammilega.com",
	}
	got := map[string]string{
		"from": c.SMTPFromEmail, "fromName": c.SMTPFromName, "replyTo": c.SMTPReplyTo, "support": c.SupportEmail,
		"info": c.InfoEmail, "billing": c.BillingEmail, "safety": c.SafetyEmail, "ads": c.AdsEmail,
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

// Setting support@ or info@ moves the addresses that follow them; SUPPORT_ALERT_EMAIL still works
func TestEmailAddressesFollowEachOther(t *testing.T) {
	clearEmailEnv(t)
	t.Setenv("SUPPORT_EMAIL", "help@example.com")
	t.Setenv("INFO_EMAIL", "hello@example.com")
	t.Setenv("SUPPORT_ALERT_EMAIL", "alerts@example.com")
	c, _ := LoadConfig()
	if c.SMTPReplyTo != "help@example.com" || c.BillingEmail != "help@example.com" {
		t.Errorf("reply-to %q billing %q should follow SUPPORT_EMAIL", c.SMTPReplyTo, c.BillingEmail)
	}
	if c.AdsEmail != "hello@example.com" {
		t.Errorf("ads %q should follow INFO_EMAIL", c.AdsEmail)
	}
	if c.SafetyEmail != "alerts@example.com" || c.SupportAlertEmail != "alerts@example.com" {
		t.Errorf("safety %q should be the old SUPPORT_ALERT_EMAIL", c.SafetyEmail)
	}

	t.Setenv("SAFETY_EMAIL", "safety@example.com")
	t.Setenv("BILLING_EMAIL", "billing@example.com")
	t.Setenv("ADS_EMAIL", "ads@example.com")
	t.Setenv("SMTP_REPLY_TO", "replies@example.com")
	c, _ = LoadConfig()
	if c.SafetyEmail != "safety@example.com" || c.BillingEmail != "billing@example.com" || c.AdsEmail != "ads@example.com" || c.SMTPReplyTo != "replies@example.com" {
		t.Errorf("own settings ignored: %+v", []string{c.SafetyEmail, c.BillingEmail, c.AdsEmail, c.SMTPReplyTo})
	}
}
