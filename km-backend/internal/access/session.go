package access

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
)

// Staff sign-in (admin platform plan, phase A02). A staff member signs in with an SMS code and then
// an email code; that creates a staff session, named by the km_staff_token cookie. Admin routes
// check the session on every request: it ends after 30 min without use, after 12 h at most, or as
// soon as it is revoked (sign out, force logout, disable).
//
// While the "login required" switch is off, an admin without a staff cookie still gets in with
// the ordinary user sign-in (as in phase A01). With it on, only a live staff session opens admin.

const (
	// StaffCookie holds the staff session token. HttpOnly, SameSite=Strict, Path /api.
	StaffCookie = "km_staff_token"
	// StaffSessionMax is the hard limit of one staff session: there is no renewal.
	StaffSessionMax = 12 * time.Hour
	// StaffIdleLimit signs a staff member out after this long without an admin request.
	StaffIdleLimit = 30 * time.Minute

	tokenTypeStaff = "staff"
)

var (
	// ErrStaffSessionEnded means the staff cookie names a session that is revoked, idle too long,
	// past its 12 h limit, or whose staff member is no longer active.
	ErrStaffSessionEnded = errors.New("access: staff session ended")
)

// StaffSession is a live staff sign-in.
type StaffSession struct {
	ID      string
	StaffID string
	UserID  string
}

// SessionChecker loads a staff session by id and refreshes its last use. It returns
// ErrStaffSessionEnded for a session that no longer counts, and other errors for a database fault.
type SessionChecker func(ctx context.Context, sessionID string) (StaffSession, error)

// LoginRequiredFunc reads the "login required" switch.
type LoginRequiredFunc func(ctx context.Context) (bool, error)

var (
	staffMu       sync.RWMutex
	staffSecret   string
	checkSession  SessionChecker
	loginRequired LoginRequiredFunc
	requiredCache struct {
		on    bool
		until time.Time
	}
)

// SetStaffAuth installs the staff session check (staff.Install does it at startup).
func SetStaffAuth(secret string, check SessionChecker, required LoginRequiredFunc) {
	staffMu.Lock()
	defer staffMu.Unlock()
	staffSecret, checkSession, loginRequired = secret, check, required
	requiredCache.until = time.Time{}
}

// ForgetLoginRequired drops the cached switch, after it changes.
func ForgetLoginRequired() {
	staffMu.Lock()
	requiredCache.until = time.Time{}
	staffMu.Unlock()
}

// IsLoginRequired reports the switch, cached for 15 s. With no staff auth installed it is off.
func IsLoginRequired(ctx context.Context) (bool, error) {
	staffMu.RLock()
	f, on, until := loginRequired, requiredCache.on, requiredCache.until
	staffMu.RUnlock()
	if f == nil {
		return false, nil
	}
	if time.Now().Before(until) {
		return on, nil
	}
	on, err := f(ctx)
	if err != nil {
		return false, err
	}
	staffMu.Lock()
	requiredCache.on, requiredCache.until = on, time.Now().Add(cacheFor)
	staffMu.Unlock()
	return on, nil
}

// IssueStaffToken signs the staff cookie value for a new session. It is a different kind of token
// from the user sign-in (typ=staff): neither is accepted in place of the other.
func IssueStaffToken(secret, userID, staffID, sessionID string, now time.Time) (string, error) {
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"typ": tokenTypeStaff,
		"sub": userID,
		"stf": staffID,
		"sid": sessionID,
		"iat": now.Unix(),
		"exp": now.Add(StaffSessionMax).Unix(),
	}).SignedString([]byte(secret))
}

// ParseStaffToken checks a staff cookie value and returns its session id.
func ParseStaffToken(secret, token string) (sessionID, userID string, err error) {
	t, err := jwt.Parse(token, func(*jwt.Token) (any, error) { return []byte(secret), nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil || !t.Valid {
		return "", "", ErrStaffSessionEnded
	}
	claims, _ := t.Claims.(jwt.MapClaims)
	typ, _ := claims["typ"].(string)
	sid, _ := claims["sid"].(string)
	sub, _ := claims["sub"].(string)
	if typ != tokenTypeStaff || sid == "" || sub == "" {
		return "", "", ErrStaffSessionEnded
	}
	return sid, sub, nil
}

const localStaffSession = "staff_session"

type sessionResult struct {
	sess *StaffSession
	err  error
}

// CurrentStaffSession returns the request's live staff session: nil with no staff cookie,
// ErrStaffSessionEnded for a cookie whose session no longer counts. The result is kept for the
// rest of the request. A database fault is returned as is (callers fail closed).
func CurrentStaffSession(c *fiber.Ctx) (*StaffSession, error) {
	if r, ok := c.Locals(localStaffSession).(sessionResult); ok {
		return r.sess, r.err
	}
	sess, err := loadStaffSession(c)
	c.Locals(localStaffSession, sessionResult{sess, err})
	return sess, err
}

func loadStaffSession(c *fiber.Ctx) (*StaffSession, error) {
	token := c.Cookies(StaffCookie)
	if token == "" {
		return nil, nil
	}
	staffMu.RLock()
	secret, check := staffSecret, checkSession
	staffMu.RUnlock()
	if check == nil || secret == "" {
		return nil, ErrStaffSessionEnded
	}
	sid, sub, err := ParseStaffToken(secret, token)
	if err != nil {
		return nil, err
	}
	sess, err := check(c.UserContext(), sid)
	if err != nil {
		return nil, err
	}
	if sess.UserID != sub {
		return nil, ErrStaffSessionEnded
	}
	return &sess, nil
}

// gateError is why a request may not use admin powers: nil means it may (go on to the grant).
type gateError struct {
	status int
	body   fiber.Map
}

// staffGate applies the staff sign-in rules for a request that already passed AuthMiddleware.
//   - A staff cookie whose session ended: 401 (sign in again), whatever the switch says.
//   - A live staff session for another account than the signed-in user: 401.
//   - No staff cookie while the switch is on: 401.
//   - No staff cookie while the switch is off: the old rule (the Mongo admin role) decides.
func staffGate(c *fiber.Ctx) *gateError {
	sess, err := CurrentStaffSession(c)
	switch {
	case errors.Is(err, ErrStaffSessionEnded):
		return &gateError{fiber.StatusUnauthorized, fiber.Map{
			"error": "Your admin session has ended. Please sign in again.", "code": "STAFF_SESSION_ENDED"}}
	case err != nil:
		return &gateError{fiber.StatusServiceUnavailable, fiber.Map{"error": "Please try again in a moment"}}
	}
	userID, _ := c.Locals("user_id").(string)
	if sess != nil {
		if sess.UserID != userID {
			return &gateError{fiber.StatusUnauthorized, fiber.Map{
				"error": "Your admin session has ended. Please sign in again.", "code": "STAFF_SESSION_ENDED"}}
		}
		return nil
	}
	on, err := IsLoginRequired(c.UserContext())
	if err != nil {
		return &gateError{fiber.StatusServiceUnavailable, fiber.Map{"error": "Please try again in a moment"}}
	}
	if on {
		return &gateError{fiber.StatusUnauthorized, fiber.Map{
			"error": "Please sign in to the admin area.", "code": "STAFF_SIGNIN_REQUIRED"}}
	}
	return nil
}

// GateCheck applies the staff sign-in rules without writing any audit row (for the "who am I"
// endpoint). ok false comes with the status and body to answer.
func GateCheck(c *fiber.Ctx) (status int, body fiber.Map, ok bool) {
	if ge := staffGate(c); ge != nil {
		return ge.status, ge.body, false
	}
	return 0, nil, true
}
