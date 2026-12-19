package access

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
)

// ActionDenied is the audit action for a staff member trying something their role does not allow.
const ActionDenied = "access.denied"

// Entry is one row of the audit log (app.audit_log). The log is append-only: the server can add
// and read rows, never change or delete them; rows older than a year are purged.
type Entry struct {
	ID         int64           `json:"id"`
	At         time.Time       `json:"at"`
	StaffID    string          `json:"staff_id,omitempty"`
	UserID     string          `json:"user_id,omitempty"`
	RoleKey    string          `json:"role_key,omitempty"`
	Action     string          `json:"action"`
	Permission Permission      `json:"permission,omitempty"`
	Method     string          `json:"method,omitempty"`
	Path       string          `json:"path,omitempty"`
	TargetType string          `json:"target_type,omitempty"`
	TargetID   string          `json:"target_id,omitempty"`
	Before     json.RawMessage `json:"before,omitempty"`
	After      json.RawMessage `json:"after,omitempty"`
	Reason     string          `json:"reason,omitempty"`
	IP         string          `json:"ip,omitempty"`
	UserAgent  string          `json:"user_agent,omitempty"`
}

// AuditWriter stores one entry.
type AuditWriter func(ctx context.Context, e Entry) error

var (
	writerMu sync.RWMutex
	writer   AuditWriter
)

// SetAuditWriter installs the audit store (staff.Install does it at startup).
func SetAuditWriter(w AuditWriter) {
	writerMu.Lock()
	defer writerMu.Unlock()
	writer = w
}

// Log stores an audit entry built outside an admin route (staff sign-in, invite accepted). Like
// every audit write it is best effort and never fails the caller.
func Log(e Entry) {
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	write(nil, e)
}

// write stores e. It is best effort: the action it describes has already happened, so a failure
// is logged loudly and never turned into an error for the person who did it.
func write(_ *fiber.Ctx, e Entry) {
	writerMu.RLock()
	w := writer
	writerMu.RUnlock()
	if w == nil {
		log.Printf("AUDIT NOT STORED (no writer): %s %s/%s by user %s", e.Action, e.TargetType, e.TargetID, e.UserID)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := w(ctx, e); err != nil {
		log.Printf("AUDIT NOT STORED: %s %s/%s by user %s: %v", e.Action, e.TargetType, e.TargetID, e.UserID, err)
	}
}
