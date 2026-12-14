package notification

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
	"time"

	"km-backend/internal/config"
)

var headerCfg = &config.Config{SMTPFromEmail: "no-reply@kaammilega.com", SMTPFromName: "Kaam Milega", SMTPReplyTo: "support@kaammilega.com"}

func parseMessage(t *testing.T, raw string) *mail.Message {
	t.Helper()
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("not a valid email: %v", err)
	}
	return msg
}

// Every kind of email (plain, calendar invite, with attachments) comes from no-reply@ and
// sends replies to support@
func TestEveryEmailRepliesToSupport(t *testing.T) {
	ev := CalendarEvent{UID: "x", Start: time.Now(), Length: time.Hour, Summary: "Interview"}
	messages := map[string]string{
		"html":       htmlMessage(headerCfg, "a@example.com", "Hello ₹", "<p>hi</p>"),
		"calendar":   calendarMessage(headerCfg, "a@example.com", "Hello ₹", "<p>hi</p>", ev),
		"attachment": attachmentMessage(headerCfg, "a@example.com", "Hello ₹", "<p>hi</p>", []Attachment{{Name: "a.pdf", ContentType: "application/pdf", Data: []byte("%PDF")}}),
	}
	for kind, raw := range messages {
		msg := parseMessage(t, raw)
		if got := msg.Header.Get("Reply-To"); got != "support@kaammilega.com" {
			t.Errorf("%s: Reply-To %q", kind, got)
		}
		from, err := mail.ParseAddress(msg.Header.Get("From"))
		if err != nil || from.Address != "no-reply@kaammilega.com" || from.Name != "Kaam Milega" {
			t.Errorf("%s: From %q (%v)", kind, msg.Header.Get("From"), err)
		}
		subject, _ := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
		if subject != "Hello ₹" || msg.Header.Get("To") != "a@example.com" {
			t.Errorf("%s: Subject %q To %q", kind, subject, msg.Header.Get("To"))
		}
	}
}

// With no reply address set (tests, old config), replies still go to the support default
func TestReplyToFallsBackToSupport(t *testing.T) {
	msg := parseMessage(t, htmlMessage(&config.Config{SMTPFromEmail: "no-reply@kaammilega.com"}, "a@example.com", "Hi", "x"))
	if got := msg.Header.Get("Reply-To"); got != config.DefaultSupportEmail {
		t.Fatalf("Reply-To %q", got)
	}
}

// An email with files is multipart/mixed: the HTML first, then each file, byte for byte
func TestAttachmentMessageCarriesTheFiles(t *testing.T) {
	pdf := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte{0, 255, 10, 13}, 100)...)
	raw := attachmentMessage(headerCfg, "a@example.com", "Your bill", "<p>Your bill is attached.</p>",
		[]Attachment{{Name: "KaamMilega-booking-1234.pdf", ContentType: "application/pdf", Data: pdf}})
	msg := parseMessage(t, raw)
	mediaType, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/mixed" {
		t.Fatalf("Content-Type %q (%v)", msg.Header.Get("Content-Type"), err)
	}
	r := multipart.NewReader(msg.Body, params["boundary"])

	html, err := r.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	if ct := html.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("first part %q", ct)
	}
	if body := decodePart(t, html); !strings.Contains(string(body), "Your bill is attached.") {
		t.Fatalf("html part %q", body)
	}

	file, err := r.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	if file.FileName() != "KaamMilega-booking-1234.pdf" || !strings.HasPrefix(file.Header.Get("Content-Type"), "application/pdf") {
		t.Fatalf("file part %q %q", file.FileName(), file.Header.Get("Content-Type"))
	}
	got := decodePart(t, file)
	if !bytes.Equal(got, pdf) {
		t.Fatalf("file bytes changed: %d bytes, want %d", len(got), len(pdf))
	}
	if _, err := r.NextPart(); err != io.EOF {
		t.Fatalf("extra part: %v", err)
	}
}

// decodePart is a base64 part's content
func decodePart(t *testing.T, p *multipart.Part) []byte {
	t.Helper()
	if p.Header.Get("Content-Transfer-Encoding") != "base64" {
		t.Fatalf("part not base64: %q", p.Header.Get("Content-Transfer-Encoding"))
	}
	data, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, p))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The stand-in mailer used without SMTP settings doesn't count as able to send
func TestCanDeliver(t *testing.T) {
	if CanDeliver(nil) || CanDeliver(&noopMailer{}) || !CanDeliver(&smtpMailer{}) {
		t.Fatal("CanDeliver is wrong")
	}
}
