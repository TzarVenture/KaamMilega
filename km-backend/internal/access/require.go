package access

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
)

// ErrNotStaff means the user has no active staff access (no staff row, or a disabled one).
var ErrNotStaff = errors.New("access: not active staff")

// Grant is what one staff member may do.
type Grant struct {
	StaffID string
	RoleKey string
	Perms   []Permission
}

// Has reports whether the grant includes p. Super admin always has every permission, whatever
// rows the database holds, so nobody can lock themselves out by editing the role grid.
func (g Grant) Has(p Permission) bool {
	return g.RoleKey == RoleSuperAdmin || slices.Contains(g.Perms, p)
}

// Resolver loads a user's staff grant. It returns ErrNotStaff when the user has no active access.
type Resolver func(ctx context.Context, userID string) (Grant, error)

var (
	resolverMu sync.RWMutex
	resolver   Resolver
	cache      = map[string]cachedGrant{}
)

type cachedGrant struct {
	grant Grant
	err   error
	until time.Time
}

// cacheFor matches the session check: a role change reaches every request within 15 s.
const cacheFor = 15 * time.Second

// SetResolver installs the grant loader (staff.Install does it at startup). With none installed,
// every admin route is denied.
func SetResolver(r Resolver) {
	resolverMu.Lock()
	defer resolverMu.Unlock()
	resolver = r
	cache = map[string]cachedGrant{}
}

// Forget drops a user's cached grant, so a role change, disable or enable applies on their next
// request (on this server; others catch up within 15 s).
func Forget(userID string) {
	resolverMu.Lock()
	delete(cache, userID)
	resolverMu.Unlock()
}

// ForgetAll drops every cached grant, after a role's permissions change (it touches everyone with
// that role at once).
func ForgetAll() {
	resolverMu.Lock()
	cache = map[string]cachedGrant{}
	resolverMu.Unlock()
}

func resolve(ctx context.Context, userID string) (Grant, error) {
	resolverMu.RLock()
	r := resolver
	hit, ok := cache[userID]
	resolverMu.RUnlock()
	if r == nil {
		return Grant{}, errors.New("access: no permission resolver installed")
	}
	if ok && time.Now().Before(hit.until) {
		return hit.grant, hit.err
	}
	g, err := r(ctx, userID)
	if err != nil && !errors.Is(err, ErrNotStaff) {
		return Grant{}, err // a database error is not cached
	}
	resolverMu.Lock()
	cache[userID] = cachedGrant{grant: g, err: err, until: time.Now().Add(cacheFor)}
	resolverMu.Unlock()
	return g, err
}

const (
	localGrant    = "staff_grant"
	localPerm     = "staff_permission"
	localRecorded = "audit_recorded"
)

// RequirePermission lets the request through only for a signed-in admin whose staff role has p.
// Put it on each admin route (never in Group arguments: a group's handlers also run for every
// other route under the same prefix). It must come after AuthMiddleware.
//
// After the handler, a successful POST/PUT/PATCH/DELETE writes one audit row, unless the handler
// already wrote a richer one with Record. Audit writing is best effort: a failure is logged and
// never changes the response.
func RequirePermission(p Permission) fiber.Handler {
	return func(c *fiber.Ctx) error {
		// Staff are also users with the "admin" role (an invite adds it after the staff row). A
		// member gets 403 here, never the 401 below that would sign them out of the website.
		if !middleware.HasRole(c, "admin") {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Access denied"})
		}
		// The staff sign-in (phase A02): an ended staff session, or no staff session while the
		// "login required" switch is on, stops here
		if ge := staffGate(c); ge != nil {
			return c.Status(ge.status).JSON(ge.body)
		}
		userID, _ := c.Locals("user_id").(string)
		g, err := resolve(c.UserContext(), userID)
		switch {
		case errors.Is(err, ErrNotStaff):
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Access denied"})
		case err != nil:
			log.Printf("access: loading staff grant for %s: %v", userID, err)
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "Please try again in a moment"})
		}
		c.Locals(localGrant, g)
		c.Locals(localPerm, p)
		if !g.Has(p) {
			write(c, entryFor(c, ActionDenied))
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Your role does not allow this"})
		}

		if err := c.Next(); err != nil {
			return err
		}
		if isWrite(c.Method()) && c.Response().StatusCode() < 400 && c.Locals(localRecorded) == nil {
			write(c, entryFor(c, c.Method()+" "+c.Route().Path))
		}
		return nil
	}
}

func isWrite(method string) bool {
	switch method {
	case fiber.MethodPost, fiber.MethodPut, fiber.MethodPatch, fiber.MethodDelete:
		return true
	}
	return false
}

// Allows reports whether the signed-in user is staff whose role has p. It is for handlers outside
// the admin routes that give staff extra power (for example deleting anyone's post). Any error
// counts as no.
func Allows(c *fiber.Ctx, p Permission) bool {
	if !middleware.HasRole(c, "admin") || staffGate(c) != nil {
		return false
	}
	userID, _ := c.Locals("user_id").(string)
	g, err := resolve(c.UserContext(), userID)
	return err == nil && g.Has(p)
}

// CurrentGrant is the staff grant RequirePermission loaded for this request.
func CurrentGrant(c *fiber.Ctx) (Grant, bool) {
	g, ok := c.Locals(localGrant).(Grant)
	return g, ok
}

// Record writes an audit row with before/after values for this request, in place of the automatic
// one. Call it from a handler after the change succeeded. before and after are stored as JSON;
// never pass secrets (bank numbers, OTPs, tokens). It never fails the request.
func Record(c *fiber.Ctx, action, targetType, targetID string, before, after any, reason string) {
	e := entryFor(c, action)
	e.TargetType, e.TargetID, e.Reason = targetType, targetID, reason
	e.Before, e.After = toJSON(before), toJSON(after)
	write(c, e)
	c.Locals(localRecorded, true)
}

func toJSON(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

func entryFor(c *fiber.Ctx, action string) Entry {
	g, _ := CurrentGrant(c)
	p, _ := c.Locals(localPerm).(Permission)
	userID, _ := c.Locals("user_id").(string)
	e := Entry{
		At:         time.Now().UTC(),
		StaffID:    g.StaffID,
		UserID:     userID,
		RoleKey:    g.RoleKey,
		Action:     action,
		Permission: p,
		Method:     c.Method(),
		Path:       c.Route().Path,
		TargetType: targetType(c.Route().Path),
		IP:         middleware.ClientIP(c),
		UserAgent:  truncate(c.Get(fiber.HeaderUserAgent), 300),
	}
	if params := c.Route().Params; len(params) > 0 {
		e.TargetID = truncate(c.Params(params[0]), 200)
	}
	return e
}

// targetType is the first path part after /api/ (and after /api/admin/): "/api/admin/ads/:id" is
// "ads", "/api/skills/:id" is "skills".
func targetType(path string) string {
	rest := strings.TrimPrefix(path, "/api/")
	rest = strings.TrimPrefix(rest, "admin/")
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

func truncate(s string, n int) string {
	// Cut back to the start of a character, so a multi-byte letter is never split (Postgres
	// rejects broken UTF-8 and the audit row would be lost)
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
