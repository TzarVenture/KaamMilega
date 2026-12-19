package access

import (
	"context"
	"errors"
	"sync"
	"time"

	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
)

// Staff sign-in (admin platform plan, phase A02; staff kept apart from member accounts in A03b).
//
// A staff member signs in with an SMS code and then an email code (the SMS code alone, while the
// "email code required" switch is off, for staff who have no email yet). That creates a staff
// session, named by the km_staff_token cookie. It is the only thing that opens the admin area:
// admin routes run StaffAuth instead of the member sign-in, and a member token, even one whose
// account carries the old admin label, is never looked at there. The session ends after 30 min
// without use, after 12 h at most, or as soon as it is revoked (sign out, force logout, disable).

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

// StaffSession is a live staff sign-in. UserID is the member account linked to the staff row: the
// admin handlers still record "who did it" by that id, but it never brings that account's own
// data (notifications, wallet, chats) into the admin area.
type StaffSession struct {
	ID      string
	StaffID string
	UserID  string
}

// SessionChecker loads a staff session by id and refreshes its last use. It returns
// ErrStaffSessionEnded for a session that no longer counts, and other errors for a database fault.
type SessionChecker func(ctx context.Context, sessionID string) (StaffSession, error)

var (
	staffMu      sync.RWMutex
	staffSecret  string
	checkSession SessionChecker
)

// SetStaffAuth installs the staff session check (staff.Install does it at startup).
func SetStaffAuth(secret string, check SessionChecker) {
	staffMu.Lock()
	defer staffMu.Unlock()
	staffSecret, checkSession = secret, check
}

// IssueStaffToken signs the staff cookie value for a new session. It is a different kind of token
// from the member sign-in (typ=staff): neither is accepted in place of the other.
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

// localStaff holds the *StaffSession StaffAuth accepted for this request.
const localStaff = "staff_session"

// CurrentStaffSession is the staff session StaffAuth accepted for this request, or nil for a
// request that did not come through StaffAuth (a member request).
func CurrentStaffSession(c *fiber.Ctx) *StaffSession {
	s, _ := c.Locals(localStaff).(*StaffSession)
	return s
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

var (
	errBodySessionEnded = fiber.Map{"error": "Your admin session has ended. Please sign in again.", "code": "STAFF_SESSION_ENDED"}
	errBodySignIn       = fiber.Map{"error": "Please sign in to the admin area.", "code": "STAFF_SIGNIN_REQUIRED"}
	errBodyRetry        = fiber.Map{"error": "Please try again in a moment"}
)

// StaffAuth signs a request in with the staff session only, in place of the member sign-in. It
// never reads the Authorization header or the member cookie. With no staff cookie, or one whose
// session ended, the answer is 401 with code STAFF_SIGNIN_REQUIRED or STAFF_SESSION_ENDED (the
// admin pages then show the staff sign-in; the member sign-in on the same browser is untouched).
//
// It sets user_id (the linked account, for handlers that record who acted) and roles ["admin"],
// so the admin handlers written for the old sign-in keep working.
func StaffAuth() fiber.Handler {
	return func(c *fiber.Ctx) error {
		sess, err := loadStaffSession(c)
		switch {
		case errors.Is(err, ErrStaffSessionEnded):
			return c.Status(fiber.StatusUnauthorized).JSON(errBodySessionEnded)
		case err != nil:
			return c.Status(fiber.StatusServiceUnavailable).JSON(errBodyRetry)
		case sess == nil:
			return c.Status(fiber.StatusUnauthorized).JSON(errBodySignIn)
		}
		c.Locals(localStaff, sess)
		c.Locals("user_id", sess.UserID)
		c.Locals("roles", []string{"admin"})
		return c.Next()
	}
}

// MemberOrStaff is for the few shared routes the admin area also uses (file uploads and file
// links). A request from the admin area (the X-KM-Portal: admin header) signs in with StaffAuth;
// any other with the member sign-in. The header only picks which sign-in is checked.
func MemberOrStaff(jwtSecret string) fiber.Handler {
	member, staff := middleware.AuthMiddleware(jwtSecret), StaffAuth()
	return func(c *fiber.Ctx) error {
		if middleware.IsAdminPortal(c) {
			return staff(c)
		}
		return member(c)
	}
}
