package config

import (
	"os"
	"strings"
)

// Company email addresses. Every one is a setting with a working default, so the app sends and
// routes mail correctly before the mailboxes exist; set the env names in Dokploy to change them.
//
//	no-reply@  sends every email (SMTP_FROM_EMAIL); nobody reads it, so replies go to support@
//	support@   help for users; Reply-To of every email (SUPPORT_EMAIL, SMTP_REPLY_TO)
//	info@      general contact in email footers (INFO_EMAIL)
//	billing@   withdrawal and refund requests (BILLING_EMAIL, default support@)
//	safety@    SOS and booking reports (SAFETY_EMAIL, default SUPPORT_ALERT_EMAIL, then support@)
//	ads@       recruiter ad sales leads (ADS_EMAIL, default info@)
const (
	DefaultFromName     = "Kaam Milega"
	DefaultSupportEmail = "support@kaammilega.com"
	DefaultInfoEmail    = "info@kaammilega.com"
)

type emailAddresses struct{ replyTo, support, info, billing, safety, ads string }

func loadEmailAddresses() emailAddresses {
	var a emailAddresses
	a.support = orDefault("SUPPORT_EMAIL", DefaultSupportEmail)
	a.info = orDefault("INFO_EMAIL", DefaultInfoEmail)
	a.replyTo = orDefault("SMTP_REPLY_TO", a.support)
	a.billing = orDefault("BILLING_EMAIL", a.support)
	a.safety = orDefault("SAFETY_EMAIL", orDefault("SUPPORT_ALERT_EMAIL", a.support))
	a.ads = orDefault("ADS_EMAIL", a.info)
	return a
}

// orDefault is the setting, or fallback when it is missing or blank
func orDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// Support is the support address, or the company default when the config has none (tests)
func (c *Config) Support() string {
	if c != nil && c.SupportEmail != "" {
		return c.SupportEmail
	}
	return DefaultSupportEmail
}

// Info is the general contact address, or the company default when the config has none
func (c *Config) Info() string {
	if c != nil && c.InfoEmail != "" {
		return c.InfoEmail
	}
	return DefaultInfoEmail
}
