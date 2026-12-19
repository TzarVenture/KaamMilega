package access

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"
)

// Alert is one item for the admin team inbox (app.staff_alerts): something landed in a work
// queue. Staff see it only when their role has Permission, the permission needed to act on it.
// Alerts never hold personal details beyond a name: the linked admin page shows the rest.
type Alert struct {
	Kind       string     // short key, such as "kyc.submitted"
	Permission Permission // who sees it
	Title      string     // one line, such as "New worker ID check"
	Body       string     // optional second line
	Link       string     // an admin page, such as /admin/worker-kyc
	TargetType string
	TargetID   string
}

// AlertWriter stores one alert.
type AlertWriter func(ctx context.Context, a Alert) error

var (
	alertMu     sync.RWMutex
	alertWriter AlertWriter
	// alertAsync runs the write; tests swap it to run inline
	alertAsync = func(f func()) { go f() }
)

// SetAlertWriter installs the inbox store (staff.Install does it at startup).
func SetAlertWriter(w AlertWriter) {
	alertMu.Lock()
	defer alertMu.Unlock()
	alertWriter = w
}

// Notify adds an alert to the admin team inbox. Feature packages call it after the member's
// action succeeded. It is best effort and runs in the background: a failure is only logged and
// never slows or fails the member's request.
func Notify(a Alert) {
	alertMu.RLock()
	w := alertWriter
	alertMu.RUnlock()
	if w == nil {
		return
	}
	// Own copies: Fiber reuses the memory behind request strings (c.Params, c.Query) once the
	// handler returns, and the write below runs after that
	a.Kind = strings.Clone(a.Kind)
	a.Permission = Permission(strings.Clone(string(a.Permission)))
	a.Title = strings.Clone(clip(a.Title, 200))
	a.Body = strings.Clone(clip(a.Body, 500))
	a.Link = strings.Clone(a.Link)
	a.TargetType = strings.Clone(a.TargetType)
	a.TargetID = strings.Clone(a.TargetID)
	if !strings.HasPrefix(a.Link, "/admin") {
		a.Link = ""
	}
	alertAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := w(ctx, a); err != nil {
			log.Printf("staff inbox: storing %s alert: %v", a.Kind, err)
		}
	})
}

func clip(s string, n int) string { return truncate(strings.TrimSpace(s), n) }
