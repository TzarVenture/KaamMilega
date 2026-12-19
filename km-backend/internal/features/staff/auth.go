package staff

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/big"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"km-backend/internal/access"
	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/features/notification"
	"km-backend/internal/features/sms"

	"github.com/google/uuid"
)

// Staff sign-in (admin platform plan, phase A02).
//
// Sign-in: start (mobile) → SMS code → email code → staff session. Joining from an invite is the
// same, except that start takes the invite token and the mobile the person chooses, and the email
// code goes to the invited address. Every step answers the same way for a mobile that is not
// staff, so the sign-in page never reveals who is on the team.

// Accounts is what the staff sign-in needs from user accounts (user.StaffAccounts meets it).
type Accounts interface {
	// LookupMobile returns the account id for a mobile, or "" when there is none. A suspended or
	// closed account is an error.
	LookupMobile(ctx context.Context, mobile string) (string, error)
	// CreateForStaff makes an account for a new staff member (an ordinary member, no admin role).
	CreateForStaff(ctx context.Context, mobile, name string) (string, error)
	// GrantAdmin adds the admin label to the account. Call it only once the staff row exists. The
	// label opens nothing any more (only a staff session does); it marks the account as a team
	// member's, so its mobile and email (which the staff sign-in uses) can only be changed by
	// someone who manages roles, and it keeps the account out of member suggestions and counts.
	GrantAdmin(ctx context.Context, userID string) error
	// RevokeAdmin takes the admin label off again, once the person is removed from the team.
	RevokeAdmin(ctx context.Context, userID string) error
}

const (
	codeLife       = 10 * time.Minute
	challengeLife  = 20 * time.Minute
	resendCooldown = 30 * time.Second
	maxCodesHour   = 5
	maxAttempts    = 5
	// InviteLife is how long an invite link works.
	InviteLife = 48 * time.Hour
)

var (
	errCodeInvalid  = apperr.New("OTP_INVALID", "That code didn't work. Try again.")
	errCodeExpired  = apperr.New("OTP_EXPIRED", "This code has expired or was already used. Start again.")
	errTooManyTries = apperr.New("OTP_TOO_MANY_ATTEMPTS", "Too many wrong tries. Start again to get a new code.")
	errBadMobile    = apperr.New("MOBILE_INVALID", "Please enter a valid 10-digit mobile number.")
	errEmailMissing = apperr.New("STAFF_EMAIL_MISSING", "Your admin account has no email yet, and the admin area now needs one. Ask a Super admin to add it on the Staff page.")
	errSendFailed   = apperr.New("SEND_FAILED", "We couldn't send the email code. Try again in a minute.")
)

var emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

// Auth runs the staff sign-in and invite join.
type Auth struct {
	repo     *Repository
	accounts Accounts
	sms      sms.SMSService
	mailer   notification.Mailer
	cfg      *config.Config
	// alerts are sent in the background; tests swap it to run inline
	goAsync func(func())
}

func NewAuth(repo *Repository, accounts Accounts, smsService sms.SMSService, mailer notification.Mailer, cfg *config.Config) *Auth {
	return &Auth{repo: repo, accounts: accounts, sms: smsService, mailer: mailer, cfg: cfg, goAsync: func(f func()) { go f() }}
}

// Client is who is signing in, for the session row, the audit log and the new-device check.
type Client struct {
	IP        string
	UserAgent string
	Device    string // the km_staff_device cookie ("" for a device never seen)
}

// Result is the outcome of a code step.
type Result struct {
	// Step is "email" (an email code was sent) or "done" (signed in).
	Step      string `json:"step"`
	EmailHint string `json:"email_hint,omitempty"`
	// Done only. SingleFactor marks a sign-in with the SMS code alone (staff with no email yet,
	// while the email code is not required); such a session ends when the switch goes on.
	Staff        *StaffInfo `json:"staff,omitempty"`
	SingleFactor bool       `json:"single_factor,omitempty"`
	Notice       string     `json:"notice,omitempty"`

	staffToken, device string
	expires            time.Time
}

// StaffInfo is who just signed in, for the admin header.
type StaffInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	RoleKey  string `json:"role_key"`
	RoleName string `json:"role_name"`
}

// ─── Start ───────────────────────────────────────────────────────────────────

// Start sends the SMS code when the mobile belongs to active staff. Any other number gets a decoy
// challenge (no SMS, no code that can match), so the reply, the 30 s cooldown and the lockout after
// five wrong codes look the same for every number.
func (a *Auth) Start(ctx context.Context, mobile string) (string, error) {
	mobile = cleanMobile(mobile)
	if len(mobile) != 10 {
		return "", errBadMobile
	}
	fake := uuid.NewString()
	decoy := challenge{Purpose: "decoy", Mobile: mobile}
	userID, err := a.accounts.LookupMobile(ctx, mobile)
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) {
			return a.sendSMSCode(ctx, decoy, fake) // a blocked account looks like any other number
		}
		return "", err
	}
	if userID == "" {
		return a.sendSMSCode(ctx, decoy, fake)
	}
	m, err := a.repo.MemberByUserID(ctx, userID)
	if err != nil {
		return "", err
	}
	if m == nil || m.Status != "active" {
		return a.sendSMSCode(ctx, decoy, fake)
	}
	return a.sendSMSCode(ctx, challenge{Purpose: "login", StaffID: nullStr(m.ID), Mobile: mobile}, fake)
}

// JoinInfo is what the join page shows before the person enters their mobile.
type JoinInfo struct {
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	RoleName  string    `json:"role_name"`
	ExpiresAt time.Time `json:"expires_at"`
}

// CheckInvite tells the join page whether its link still works.
func (a *Auth) CheckInvite(ctx context.Context, token string) (*JoinInfo, error) {
	inv, err := a.openInvite(ctx, token)
	if err != nil {
		return nil, err
	}
	return &JoinInfo{Email: inv.Email, Name: inv.Name, RoleName: inv.RoleName, ExpiresAt: inv.ExpiresAt}, nil
}

// StartJoin sends the SMS code for joining from an invite to the mobile the person entered.
func (a *Auth) StartJoin(ctx context.Context, token, mobile string) (string, error) {
	inv, err := a.openInvite(ctx, token)
	if err != nil {
		return "", err
	}
	mobile = cleanMobile(mobile)
	if len(mobile) != 10 {
		return "", errBadMobile
	}
	userID, err := a.accounts.LookupMobile(ctx, mobile)
	if err != nil {
		return "", err
	}
	if userID != "" {
		// Someone removed from the team may be invited again
		if m, err := a.repo.MemberByUserID(ctx, userID); err != nil {
			return "", err
		} else if m != nil && m.Status != "removed" {
			return "", errAlreadyStaff
		}
	}
	return a.sendSMSCode(ctx, challenge{Purpose: "join", InviteID: nullStr(inv.ID), Mobile: mobile}, uuid.NewString())
}

func (a *Auth) openInvite(ctx context.Context, token string) (*Invite, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, errInviteUsed
	}
	inv, err := a.repo.InviteByToken(ctx, hashToken(token))
	if err != nil {
		return nil, err
	}
	if inv == nil || inv.AcceptedAt != nil || inv.RevokedAt != nil || inv.Expired {
		return nil, errInviteUsed
	}
	return inv, nil
}

// sendSMSCode creates the challenge and texts its code, keeping to one code per 30 s and five an
// hour per mobile. Over the limits it answers with the last challenge or the made-up id, so the
// reply looks the same.
func (a *Auth) sendSMSCode(ctx context.Context, ch challenge, fake string) (string, error) {
	last, lastHour, err := a.repo.recentChallenges(ctx, ch.Mobile)
	if err != nil {
		return "", err
	}
	now := time.Now()
	if last != nil && now.Sub(last.CreatedAt) < resendCooldown && last.Step == "sms" && last.Purpose == ch.Purpose &&
		last.StaffID == ch.StaffID && last.InviteID == ch.InviteID {
		return last.ID, nil
	}
	if lastHour >= maxCodesHour {
		return fake, nil
	}
	code, err := newCode(smsDigits)
	if err != nil {
		return "", err
	}
	ch.CodeHash, ch.CodeExpiresAt, ch.ExpiresAt = a.hashCode(code), now.Add(codeLife), now.Add(challengeLife)
	if ch.Purpose == "decoy" {
		// A hash of a long random value: no 4-digit code can match it
		ch.CodeHash = a.hashCode(randomHex(16))
	}
	id, err := a.repo.createChallenge(ctx, ch)
	if err != nil {
		return "", err
	}
	if ch.Purpose == "decoy" {
		return id, nil
	}
	a.devLog("SMS", ch.Mobile, code)
	if _, err := a.sms.SendSMS(ctx, ch.Mobile, "KM_SMS_LOGIN_OTP", []string{code}); err != nil {
		// Same reply as for anyone else; the person asks for a new code
		log.Printf("staff: sending the sign-in SMS: %v", err)
	}
	return id, nil
}

// ─── Codes ───────────────────────────────────────────────────────────────────

// checkCode loads a challenge at the given step and checks its code. A wrong code counts towards
// the lock; an unknown challenge answers like a wrong code.
func (a *Auth) checkCode(ctx context.Context, id, step, code string) (*challenge, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, errCodeInvalid
	}
	ch, err := a.repo.getChallenge(ctx, id)
	if err != nil {
		return nil, err
	}
	if ch == nil {
		return nil, errCodeInvalid
	}
	switch {
	case ch.Step == "locked":
		return nil, errTooManyTries
	case ch.Step != step:
		return nil, errCodeExpired
	case !time.Now().Before(ch.ExpiresAt) || !time.Now().Before(ch.CodeExpiresAt):
		return nil, errCodeExpired
	}
	if !hmac.Equal([]byte(ch.CodeHash), []byte(a.hashCode(code))) {
		locked, err := a.repo.wrongCode(ctx, ch.ID, maxAttempts)
		if err != nil {
			return nil, err
		}
		if locked {
			access.Log(access.Entry{Action: "staff.signin_locked", StaffID: ch.StaffID.String, TargetType: "staff",
				TargetID: ch.StaffID.String, Reason: ch.Purpose + " " + step + " code"})
			return nil, errTooManyTries
		}
		return nil, errCodeInvalid
	}
	return ch, nil
}

// VerifySMS checks the SMS code and sends the email code. A staff member with no email yet signs
// in with the SMS code alone while the "login required" switch is off (the old admin sign-in).
func (a *Auth) VerifySMS(ctx context.Context, id, code string, client Client) (*Result, error) {
	ch, err := a.checkCode(ctx, id, "sms", code)
	if err != nil {
		return nil, err
	}
	if ch.Purpose == "decoy" {
		return nil, errCodeInvalid // never matches; kept explicit so it can never reach a join
	}
	var email, name string
	if ch.Purpose == "login" {
		m, err := a.repo.MemberByID(ctx, ch.StaffID.String)
		if err != nil {
			return nil, err
		}
		if m == nil || m.Status != "active" {
			return nil, errCodeExpired
		}
		if m.Email == "" {
			return a.signInWithoutEmail(ctx, ch, m, client)
		}
		email, name = m.Email, m.Name
	} else {
		inv, err := a.repo.InviteByID(ctx, ch.InviteID.String)
		if err != nil {
			return nil, err
		}
		if inv == nil || inv.AcceptedAt != nil || inv.RevokedAt != nil || inv.Expired {
			return nil, errInviteUsed
		}
		email, name = inv.Email, inv.Name
	}

	emailCode, err := newCode(emailDigits)
	if err != nil {
		return nil, err
	}
	ok, err := a.repo.advanceToEmail(ctx, ch.ID, email, a.hashCode(emailCode), time.Now().Add(codeLife))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errCodeExpired
	}
	a.devLog("email", email, emailCode)
	if err := a.mailer.SendEmailOTP(notification.EmailOTPParams{ToEmail: email, Code: emailCode, Purpose: "staff_login", UserName: firstName(name)}); err != nil {
		log.Printf("staff: sending the sign-in email: %v", err)
		return nil, errSendFailed
	}
	return &Result{Step: "email", EmailHint: maskEmail(email)}, nil
}

// signInWithoutEmail is the bridge for staff who have no email yet: while the email code is not
// required they get a staff session after the SMS code alone, marked single-factor. It never signs
// them in to their member account.
func (a *Auth) signInWithoutEmail(ctx context.Context, ch *challenge, m *Member, client Client) (*Result, error) {
	on, err := a.repo.LoginRequired(ctx)
	if err != nil {
		return nil, err
	}
	if on {
		return nil, errEmailMissing
	}
	if ok, err := finishChallenge(a.repo.pg.DB.WithContext(ctx), ch.ID, "sms"); err != nil {
		return nil, err
	} else if !ok {
		return nil, errCodeExpired
	}
	res, err := a.openSession(ctx, m, ch, client, true)
	if err != nil {
		return nil, err
	}
	res.Notice = "Your admin account has no email yet. Ask a Super admin to add one: soon the admin area will need it to sign in."
	return res, nil
}

// VerifyEmail checks the email code and signs in with a staff session (never the member sign-in).
// For an invite it first adds the person to the team.
func (a *Auth) VerifyEmail(ctx context.Context, id, code string, client Client) (*Result, error) {
	ch, err := a.checkCode(ctx, id, "email", code)
	if err != nil {
		return nil, err
	}
	var m *Member
	if ch.Purpose == "join" {
		if m, err = a.join(ctx, ch); err != nil {
			return nil, err
		}
	} else {
		if m, err = a.repo.MemberByID(ctx, ch.StaffID.String); err != nil {
			return nil, err
		}
		if m == nil || m.Status != "active" {
			return nil, errCodeExpired
		}
		if ok, err := finishChallenge(a.repo.pg.DB.WithContext(ctx), ch.ID, "email"); err != nil {
			return nil, err
		} else if !ok {
			return nil, errCodeExpired
		}
		// Repairs a join that stopped before the admin label was added (the staff row exists)
		if err := a.accounts.GrantAdmin(ctx, m.UserID); err != nil {
			return nil, err
		}
	}
	return a.openSession(ctx, m, ch, client, false)
}

// openSession creates the staff session, remembers the device and writes the sign-in audit row.
func (a *Auth) openSession(ctx context.Context, m *Member, ch *challenge, client Client, singleFactor bool) (*Result, error) {
	device := client.Device
	if len(device) != 64 {
		device = randomHex(32)
	}
	deviceHash := hashToken(device)
	now := time.Now()
	expires := now.Add(access.StaffSessionMax)
	sid, err := a.repo.CreateSession(ctx, m.ID, client.IP, truncate(client.UserAgent, 300), deviceHash, expires, singleFactor)
	if err != nil {
		return nil, err
	}
	staffToken, err := access.IssueStaffToken(a.cfg.JWTSecret, m.UserID, m.ID, sid, now)
	if err != nil {
		return nil, err
	}
	if err := a.repo.MarkSignedIn(ctx, m.ID, ch.Mobile); err != nil {
		return nil, err
	}
	isNew, err := a.repo.RememberDevice(ctx, m.ID, deviceHash)
	if err != nil {
		log.Printf("staff: remembering a device: %v", err)
	}

	action := "staff.signin"
	switch {
	case ch.Purpose == "join":
		action = "staff.invite_accept"
	case singleFactor:
		action = "staff.signin_without_email"
	}
	access.Log(access.Entry{Action: action, StaffID: m.ID, UserID: m.UserID, RoleKey: m.RoleKey, TargetType: "staff",
		TargetID: m.ID, IP: client.IP, UserAgent: truncate(client.UserAgent, 300)})
	if isNew && ch.Purpose == "login" {
		a.goAsync(func() { a.alertNewDevice(m, client, now) })
	}
	if ch.Purpose == "join" && m.RoleKey == access.RoleSuperAdmin {
		alertSupers(a.goAsync, a.repo, a.mailer, a.cfg, "New Super admin: "+m.Name,
			m.Name+" accepted an invite and joined the admin team as a Super admin.",
			[][2]string{{"Staff member", m.Name}, {"Email", m.Email}}, "/admin/staff", "Open the Staff page")
	}
	return &Result{Step: "done", Staff: &StaffInfo{ID: m.ID, Name: m.Name, RoleKey: m.RoleKey, RoleName: m.RoleName},
		SingleFactor: singleFactor, staffToken: staffToken, device: device, expires: expires}, nil
}

// join adds the invited person to the team: the staff row with the invite's role first (in one
// transaction with using up the invite), and only then the admin role on their account. In the
// other order a failure in between would leave an admin with no staff row, whom the A01 start-up
// sync makes Super admin.
func (a *Auth) join(ctx context.Context, ch *challenge) (*Member, error) {
	inv, err := a.repo.InviteByID(ctx, ch.InviteID.String)
	if err != nil {
		return nil, err
	}
	if inv == nil || inv.AcceptedAt != nil || inv.RevokedAt != nil || inv.Expired {
		return nil, errInviteUsed
	}
	userID, err := a.accounts.LookupMobile(ctx, ch.Mobile)
	if err != nil {
		return nil, err
	}
	if userID == "" {
		if userID, err = a.accounts.CreateForStaff(ctx, ch.Mobile, inv.Name); err != nil {
			return nil, err
		}
	}
	staffID, err := a.repo.acceptInvite(ctx, ch.ID, inv.ID, userID, inv.Name, ch.Mobile)
	if err != nil {
		return nil, err
	}
	if err := a.accounts.GrantAdmin(ctx, userID); err != nil {
		return nil, fmt.Errorf("you joined the team, but setting up access failed; sign in again: %w", err)
	}
	m, err := a.repo.MemberByID(ctx, staffID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("staff row missing after join")
	}
	return m, nil
}

// Logout ends the staff session named by the cookie (if any).
func (a *Auth) Logout(ctx context.Context, staffToken string, client Client) {
	sid, userID, err := access.ParseStaffToken(a.cfg.JWTSecret, staffToken)
	if err != nil {
		return
	}
	staffID, err := a.repo.RevokeSession(ctx, sid)
	if err != nil {
		log.Printf("staff: ending a session: %v", err)
		return
	}
	if staffID != "" {
		access.Log(access.Entry{Action: "staff.signout", StaffID: staffID, UserID: userID, TargetType: "staff_session",
			TargetID: sid, IP: client.IP, UserAgent: truncate(client.UserAgent, 300)})
	}
}

// alertNewDevice emails every active Super admin about a sign-in from a device not seen before
// for this staff member. (No city: that would need a paid IP-location service.)
func (a *Auth) alertNewDevice(m *Member, client Client, at time.Time) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	supers, err := a.repo.SuperAdminEmails(ctx)
	if err != nil {
		log.Printf("staff: listing Super admins for a new-device alert: %v", err)
		return
	}
	name := m.Name
	if name == "" {
		name = "A staff member"
	}
	ist := time.FixedZone("IST", 5*3600+1800)
	for _, s := range supers {
		err := a.mailer.SendStaffNotice(notification.StaffNoticeParams{
			ToEmail: s.Email,
			Name:    firstName(s.Name),
			Subject: "New device sign-in to the admin area: " + name,
			Intro:   name + " (" + m.RoleName + ") signed in to the Kaam Milega admin area from a device we have not seen for them before.",
			Rows: [][2]string{
				{"When", at.In(ist).Format("2 January 2006, 3:04 PM") + " IST"},
				{"IP address", client.IP},
				{"Browser", truncate(client.UserAgent, 120)},
			},
			CTAURL:   strings.TrimRight(a.cfg.FrontendURL, "/") + "/admin/staff",
			CTALabel: "Open the Staff page",
			Note:     "If this was not them, disable their account on the Staff page: that signs them out at once.",
		})
		if err != nil {
			log.Printf("staff: sending a new-device alert: %v", err)
		}
	}
}

// ─── Helpers ─────────────────────────────────────────────────────────────────

// The SMS code keeps the 4 digits of the registered SMS template (as the member sign-in); the
// email code has 6.
const (
	smsDigits   = 4
	emailDigits = 6
)

func newCode(digits int) (string, error) {
	max := int64(1)
	for i := 0; i < digits; i++ {
		max *= 10
	}
	n, err := rand.Int(rand.Reader, big.NewInt(max))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", digits, n.Int64()), nil
}

// hashCode keys the code with the server secret (a 6-digit code hashed without a key could be
// reversed by trying them all).
func (a *Auth) hashCode(code string) string {
	mac := hmac.New(sha256.New, []byte("staff-code:"+a.cfg.JWTSecret))
	mac.Write([]byte(strings.TrimSpace(code)))
	return hex.EncodeToString(mac.Sum(nil))
}

// hashToken is the stored form of an invite token or device cookie (high-entropy, so a plain
// SHA-256 is enough).
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// newInviteToken is a random link token (32 bytes, URL-safe).
func newInviteToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (a *Auth) devLog(kind, to, code string) {
	if a.cfg.Environment != "production" {
		log.Printf("staff sign-in %s code for %s: %s (shown outside production only)", kind, to, code)
	}
}

func cleanMobile(mobile string) string {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, mobile)
	if len(digits) == 12 && strings.HasPrefix(digits, "91") {
		digits = digits[2:]
	}
	return digits
}

// maskEmail shows enough of an address to recognise it: "an***@gmail.com".
func maskEmail(email string) string {
	at := strings.LastIndexByte(email, '@')
	if at <= 0 {
		return email
	}
	local := email[:at]
	keep := 2
	if len(local) <= 2 {
		keep = 1
	}
	return local[:keep] + "***" + email[at:]
}

func firstName(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return ""
}

func nullStr(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
