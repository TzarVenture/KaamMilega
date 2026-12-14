package notification

import (
	"fmt"
	"mime"
	"net/mail"
	"strings"

	"km-backend/internal/config"
)

// Every email is built here, so all of them carry the same headers: sent from no-reply@
// (SMTP_FROM_EMAIL), with replies going to support@ (SMTP_REPLY_TO, default SUPPORT_EMAIL).

// Attachment is a file sent with an email, such as a PDF bill
type Attachment struct {
	Name        string // file name the reader sees
	ContentType string // e.g. application/pdf
	Data        []byte
}

// replyTo is where replies go: the reply setting, else the support address
func replyTo(cfg *config.Config) string {
	if cfg.SMTPReplyTo != "" {
		return cfg.SMTPReplyTo
	}
	return cfg.Support()
}

// writeHeaders writes From, Reply-To, To, Subject and MIME-Version (the caller adds Content-Type)
func writeHeaders(b *strings.Builder, cfg *config.Config, to, subject string) {
	from := mail.Address{Name: cfg.SMTPFromName, Address: cfg.SMTPFromEmail}
	fmt.Fprintf(b, "From: %s\r\nReply-To: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\n",
		from.String(), replyTo(cfg), to, mime.QEncoding.Encode("utf-8", subject))
}

// htmlMessage is a plain HTML email
func htmlMessage(cfg *config.Config, to, subject, htmlBody string) string {
	var b strings.Builder
	writeHeaders(&b, cfg, to, subject)
	b.WriteString("Content-Type: text/html; charset=UTF-8\r\n\r\n")
	b.WriteString(htmlBody)
	return b.String()
}

// attachmentMessage is an HTML email with files (multipart/mixed: the HTML, then each file)
func attachmentMessage(cfg *config.Config, to, subject, htmlBody string, files []Attachment) string {
	boundary := mimeBoundary()
	var b strings.Builder
	writeHeaders(&b, cfg, to, subject)
	fmt.Fprintf(&b, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n", boundary)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/html; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n%s", boundary, base64Lines(htmlBody))
	for _, f := range files {
		ct := f.ContentType
		if ct == "" {
			ct = "application/octet-stream"
		}
		name := mime.QEncoding.Encode("utf-8", f.Name)
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; name=%q\r\nContent-Disposition: attachment; filename=%q\r\nContent-Transfer-Encoding: base64\r\n\r\n%s",
			boundary, ct, name, name, base64Bytes(f.Data))
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.String()
}

// base64Bytes is data in base64, 76 characters a line
func base64Bytes(data []byte) string {
	return base64Lines(string(data))
}

// SendHTML sends one HTML email over SMTP with the shared headers. It is for code that has the
// config but no Mailer (the user service's fallback when the mailer isn't wired).
func SendHTML(cfg *config.Config, to, subject, htmlBody string) error {
	if to == "" {
		return fmt.Errorf("notification: empty recipient address")
	}
	return dialAndSend(cfg, to, subject, htmlBody)
}

// CanDeliver says whether m really sends email: false for nil and for the stand-in used when
// SMTP isn't set up, so callers don't record an email as sent when it wasn't
func CanDeliver(m interface{}) bool {
	if m == nil {
		return false
	}
	_, noop := m.(*noopMailer)
	return !noop
}
