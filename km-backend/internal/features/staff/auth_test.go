package staff

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"km-backend/internal/access"
	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/database"
	"km-backend/internal/features/notification"
	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const testSecret = "staff-test-secret"

// ─── Fakes ───────────────────────────────────────────────────────────────────

type fakeAccounts struct {
	mu       sync.Mutex
	repo     *Repository
	byMobile map[string]string
	admins   map[string]bool
	blocked  map[string]bool
	// grantSawStaffRow records whether the staff row existed when GrantAdmin ran
	grantSawStaffRow []bool
}

func newFakeAccounts(repo *Repository) *fakeAccounts {
	return &fakeAccounts{repo: repo, byMobile: map[string]string{}, admins: map[string]bool{}, blocked: map[string]bool{}}
}

func (f *fakeAccounts) LookupMobile(_ context.Context, mobile string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := f.byMobile[mobile]
	if id != "" && f.blocked[id] {
		return "", apperr.New("ACCOUNT_BLOCKED", "blocked")
	}
	return id, nil
}

func (f *fakeAccounts) CreateForStaff(_ context.Context, mobile, _ string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := primitive.NewObjectID().Hex()
	f.byMobile[mobile] = id
	return id, nil
}

func (f *fakeAccounts) RevokeAdmin(_ context.Context, userID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.admins, userID)
	return nil
}

func (f *fakeAccounts) GrantAdmin(ctx context.Context, userID string) error {
	m, err := f.repo.MemberByUserID(ctx, userID)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.grantSawStaffRow = append(f.grantSawStaffRow, err == nil && m != nil)
	f.admins[userID] = true
	return nil
}


type fakeSMS struct {
	mu   sync.Mutex
	sent map[string][]string // mobile -> codes
}

func (s *fakeSMS) SendSMS(_ context.Context, to, _ string, params []string) (interface{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent[to] = append(s.sent[to], params[0])
	return nil, nil
}

func (s *fakeSMS) last(mobile string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	codes := s.sent[mobile]
	if len(codes) == 0 {
		return ""
	}
	return codes[len(codes)-1]
}

type fakeMailer struct {
	notification.Mailer
	mu      sync.Mutex
	codes   map[string]string // email -> last code
	notices []notification.StaffNoticeParams
}

func (m *fakeMailer) SendEmailOTP(p notification.EmailOTPParams) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.codes[p.ToEmail] = p.Code
	return nil
}

func (m *fakeMailer) SendStaffNotice(p notification.StaffNoticeParams) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.notices = append(m.notices, p)
	return nil
}

type harness struct {
	repo     *Repository
	pg       *database.PostgresDB
	auth     *Auth
	accounts *fakeAccounts
	sms      *fakeSMS
	mail     *fakeMailer
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	repo, pg := newRepo(t)
	h := &harness{repo: repo, pg: pg, accounts: newFakeAccounts(repo),
		sms: &fakeSMS{sent: map[string][]string{}}, mail: &fakeMailer{codes: map[string]string{}}}
	h.auth = NewAuth(repo, h.accounts, h.sms, h.mail, &config.Config{JWTSecret: testSecret, Environment: "test", FrontendURL: "https://example.test"})
	h.auth.goAsync = func(f func()) { f() }
	access.SetAuditWriter(repo.WriteAudit)
	access.SetResolver(repo.Grant)
	access.SetStaffAuth(testSecret, repo.CheckSession)
	t.Cleanup(func() { access.SetStaffAuth("", nil) })
	return h
}

// member adds an active staff member with an account behind mobile, and returns them.
func (h *harness) member(t *testing.T, roleKey, mobile, email string) *Member {
	t.Helper()
	uid := addStaff(t, h.pg, roleKey, "active")
	if err := h.pg.DB.Exec(`UPDATE staff SET email = NULLIF(?, ''), name = ? WHERE user_id = ?`, email, "Staff "+mobile[6:], uid).Error; err != nil {
		t.Fatal(err)
	}
	h.accounts.byMobile[mobile] = uid
	h.accounts.admins[uid] = true
	m, err := h.repo.MemberByUserID(context.Background(), uid)
	if err != nil || m == nil {
		t.Fatalf("member: %v", err)
	}
	return m
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if apperr.CodeOf(err) != code {
		t.Fatalf("want %s, got %v", code, err)
	}
}

// signIn runs the whole two-code sign-in and returns the result.
func (h *harness) signIn(t *testing.T, mobile, email string) *Result {
	t.Helper()
	ctx := context.Background()
	id, err := h.auth.Start(ctx, mobile)
	if err != nil {
		t.Fatal(err)
	}
	res, err := h.auth.VerifySMS(ctx, id, h.sms.last(mobile), Client{IP: "1.2.3.4"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Step != "email" || !strings.Contains(res.EmailHint, "***@") {
		t.Fatalf("after SMS: %+v", res)
	}
	res, err = h.auth.VerifyEmail(ctx, id, h.mail.codes[email], Client{IP: "1.2.3.4", UserAgent: "test browser"})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// ─── Sign-in ─────────────────────────────────────────────────────────────────

func TestSignInWithBothCodes(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	m := h.member(t, access.RoleSupportAgent, "9000000001", "agent@example.test")
	h.member(t, access.RoleSuperAdmin, "9000000002", "boss@example.test")

	res := h.signIn(t, "9000000001", "agent@example.test")
	if res.Step != "done" || res.Staff == nil || res.Staff.ID != m.ID || res.SingleFactor || res.staffToken == "" || len(res.device) != 64 {
		t.Fatalf("result %+v", res)
	}
	sid, sub, err := access.ParseStaffToken(testSecret, res.staffToken)
	if err != nil || sub != m.UserID {
		t.Fatalf("token: %v %s", err, sub)
	}
	sess, err := h.repo.CheckSession(ctx, sid)
	if err != nil || sess.StaffID != m.ID {
		t.Fatalf("session: %+v %v", sess, err)
	}
	after, _ := h.repo.MemberByID(ctx, m.ID)
	if after.LastLoginAt == nil {
		t.Fatal("last_login_at not set")
	}
	var n int64
	h.pg.DB.Raw(`SELECT count(*) FROM audit_log WHERE action = 'staff.signin' AND staff_id = ?`, m.ID).Scan(&n)
	if n != 1 {
		t.Fatalf("audit rows: %d", n)
	}
	// A first device emails the Super admin
	if len(h.mail.notices) != 1 || h.mail.notices[0].ToEmail != "boss@example.test" {
		t.Fatalf("notices %+v", h.mail.notices)
	}
	// The same device again: no alert
	id, _ := h.auth.Start(ctx, "9000000001")
	if _, err := h.auth.VerifySMS(ctx, id, h.sms.last("9000000001"), Client{}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.auth.VerifyEmail(ctx, id, h.mail.codes["agent@example.test"], Client{Device: res.device}); err != nil {
		t.Fatal(err)
	}
	if len(h.mail.notices) != 1 {
		t.Fatalf("known device alerted again: %d", len(h.mail.notices))
	}
	// An email code can't be used twice
	if _, err := h.auth.VerifyEmail(ctx, id, h.mail.codes["agent@example.test"], Client{}); err == nil {
		t.Fatal("email code used twice")
	}
}

func TestWrongCodesLockTheAttempt(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.member(t, access.RoleFinance, "9000000003", "fin@example.test")
	id, _ := h.auth.Start(ctx, "9000000003")
	good := h.sms.last("9000000003")
	bad := "000000"
	if good == bad {
		bad = "111111"
	}
	for i := 0; i < maxAttempts-1; i++ {
		_, err := h.auth.VerifySMS(ctx, id, bad, Client{})
		wantCode(t, err, "OTP_INVALID")
	}
	_, err := h.auth.VerifySMS(ctx, id, bad, Client{})
	wantCode(t, err, "OTP_TOO_MANY_ATTEMPTS")
	_, err = h.auth.VerifySMS(ctx, id, good, Client{})
	wantCode(t, err, "OTP_TOO_MANY_ATTEMPTS")
	var n int64
	h.pg.DB.Raw(`SELECT count(*) FROM audit_log WHERE action = 'staff.signin_locked'`).Scan(&n)
	if n != 1 {
		t.Fatalf("lock audit rows: %d", n)
	}
}

func TestSameReplyForMobilesThatAreNotStaff(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.member(t, access.RoleFinance, "9000000004", "fin@example.test")
	disabled := h.member(t, access.RoleFinance, "9000000005", "off@example.test")
	h.pg.DB.Exec(`UPDATE staff SET status = 'disabled' WHERE id = ?`, disabled.ID)
	h.accounts.byMobile["9000000006"] = primitive.NewObjectID().Hex() // a member, not staff

	for _, mobile := range []string{"9000000004", "9000000005", "9000000006", "9000000007"} {
		id, err := h.auth.Start(ctx, mobile)
		if err != nil || len(id) != 36 {
			t.Fatalf("%s: %q %v", mobile, id, err)
		}
		_, err = h.auth.VerifySMS(ctx, id, "123456", Client{})
		if mobile != "9000000004" {
			wantCode(t, err, "OTP_INVALID")
		}
	}
	for _, mobile := range []string{"9000000005", "9000000006", "9000000007"} {
		if h.sms.last(mobile) != "" {
			t.Fatalf("a code went to %s", mobile)
		}
	}
	if h.sms.last("9000000004") == "" {
		t.Fatal("staff got no code")
	}

	// Probes: a second start within 30 s, and five wrong codes, look the same for every number
	h.pg.DB.Exec(`DELETE FROM staff_login_challenges`)
	for _, mobile := range []string{"9000000004", "9000000005", "9000000006", "9000000007"} {
		first, err := h.auth.Start(ctx, mobile)
		if err != nil {
			t.Fatal(err)
		}
		again, _ := h.auth.Start(ctx, mobile)
		if again != first {
			t.Fatalf("%s: a second start within 30 s gave a new id", mobile)
		}
		var err5 error
		for i := 0; i < maxAttempts; i++ {
			_, err5 = h.auth.VerifySMS(ctx, first, "00000", Client{}) // 5 digits: never a real code
		}
		wantCode(t, err5, "OTP_TOO_MANY_ATTEMPTS")
	}
}

func TestStaffWithoutEmail(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	m := h.member(t, access.RoleSuperAdmin, "9000000008", "")

	// Switch off: the SMS code alone gives a staff session marked single-code (never a member
	// sign-in)
	id, _ := h.auth.Start(ctx, "9000000008")
	res, err := h.auth.VerifySMS(ctx, id, h.sms.last("9000000008"), Client{})
	if err != nil || res.Step != "done" || !res.SingleFactor || res.staffToken == "" || res.Staff == nil {
		t.Fatalf("switch off: %+v %v", res, err)
	}
	sid, _, err := access.ParseStaffToken(testSecret, res.staffToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.repo.CheckSession(ctx, sid); err != nil {
		t.Fatalf("single-code session: %v", err)
	}
	// Switch on: that session ends at once, and a new sign-in is refused
	if err := h.repo.SetLoginRequired(ctx, true, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := h.repo.CheckSession(ctx, sid); !errors.Is(err, access.ErrStaffSessionEnded) {
		t.Fatalf("single-code session after switch on: %v", err)
	}
	if n, err := h.repo.RevokeSingleFactorSessions(ctx); err != nil || n != 1 {
		t.Fatalf("revoked %d, %v; want 1", n, err)
	}
	h.pg.DB.Exec(`UPDATE staff_login_challenges SET created_at = now() - interval '1 minute'`)
	id, _ = h.auth.Start(ctx, "9000000008")
	_, err = h.auth.VerifySMS(ctx, id, h.sms.last("9000000008"), Client{})
	wantCode(t, err, "STAFF_EMAIL_MISSING")
}

// ─── Sessions ────────────────────────────────────────────────────────────────

func TestSessionsEndWhenIdleExpiredOrRevoked(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	m := h.member(t, access.RoleFinance, "9000000009", "fin@example.test")
	newSession := func() string {
		id, err := h.repo.CreateSession(ctx, m.ID, "", "", "", time.Now().Add(access.StaffSessionMax), false)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	live := newSession()
	if _, err := h.repo.CheckSession(ctx, live); err != nil {
		t.Fatalf("live: %v", err)
	}
	idle := newSession()
	h.pg.DB.Exec(`UPDATE staff_sessions SET last_seen_at = now() - interval '31 minutes' WHERE id = ?`, idle)
	old := newSession()
	h.pg.DB.Exec(`UPDATE staff_sessions SET expires_at = now() - interval '1 second' WHERE id = ?`, old)
	revoked := newSession()
	if _, err := h.repo.RevokeSession(ctx, revoked); err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]string{"idle": idle, "expired": old, "revoked": revoked, "unknown": "00000000-0000-0000-0000-000000000000"} {
		if _, err := h.repo.CheckSession(ctx, id); !errors.Is(err, access.ErrStaffSessionEnded) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// A recent use is not written again within the minute; an older one is
	h.pg.DB.Exec(`UPDATE staff_sessions SET last_seen_at = now() - interval '5 minutes' WHERE id = ?`, live)
	if _, err := h.repo.CheckSession(ctx, live); err != nil {
		t.Fatal(err)
	}
	var age float64
	h.pg.DB.Raw(`SELECT extract(epoch FROM now() - last_seen_at) FROM staff_sessions WHERE id = ?`, live).Scan(&age)
	if age > 5 {
		t.Fatalf("last use not refreshed: %.0fs old", age)
	}
	// Disabling the staff member ends the live session too
	if err := h.repo.SetStatus(ctx, m, "disabled"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.repo.CheckSession(ctx, live); !errors.Is(err, access.ErrStaffSessionEnded) {
		t.Fatalf("after disable: %v", err)
	}
}

// adminApp is one admin route behind the real staff sign-in and permission check.
func adminApp() *fiber.App {
	app := fiber.New()
	app.Get("/api/admin/thing", access.StaffAuth(), access.RequirePermission(access.DashboardView),
		func(c *fiber.Ctx) error { return c.SendString("ok") })
	return app
}

// call sends a member sign-in for userID (which the admin route must ignore) and the staff cookie.
func call(t *testing.T, app *fiber.App, userID, staffToken string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/admin/thing", nil)
	memberToken, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": userID, "roles": []string{"user", "admin"},
		"exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte(testSecret))
	req.Header.Set("Authorization", "Bearer "+memberToken)
	if staffToken != "" {
		req.AddCookie(&http.Cookie{Name: access.StaffCookie, Value: staffToken})
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func TestAdminRoutesFollowTheStaffSession(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	m := h.member(t, access.RoleSupportAgent, "9000000010", "agent@example.test")
	app := adminApp()

	// The member sign-in alone never opens admin, with the switch off or on
	for _, on := range []bool{false, true} {
		if err := h.repo.SetLoginRequired(ctx, on, ""); err != nil {
			t.Fatal(err)
		}
		if code, body := call(t, app, m.UserID, ""); code != 401 || !strings.Contains(body, "STAFF_SIGNIN_REQUIRED") {
			t.Fatalf("switch %v, member sign-in only: %d %s", on, code, body)
		}
	}
	res := h.signIn(t, "9000000010", "agent@example.test")
	if code, body := call(t, app, m.UserID, res.staffToken); code != 200 {
		t.Fatalf("staff session: %d %s", code, body)
	}
	// Next to another account's member sign-in, the staff session still decides
	other := h.member(t, access.RoleSupportAgent, "9000000011", "other@example.test")
	if code, body := call(t, app, other.UserID, res.staffToken); code != 200 {
		t.Fatalf("other member sign-in alongside: %d %s", code, body)
	}
	// Force logout: the same cookie now gets 401 at once
	if _, err := h.repo.RevokeStaffSessions(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	if code, body := call(t, app, m.UserID, res.staffToken); code != 401 || !strings.Contains(body, "STAFF_SESSION_ENDED") {
		t.Fatalf("revoked: %d %s", code, body)
	}
	// A forged or user-type token is no staff token
	userToken, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": m.UserID, "sid": "x",
		"exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte(testSecret))
	if code, _ := call(t, app, m.UserID, userToken); code != 401 {
		t.Fatalf("user token as staff token: %d", code)
	}
}

func TestStaffTokenIsNotAUserSignIn(t *testing.T) {
	token, err := access.IssueStaffToken(testSecret, primitive.NewObjectID().Hex(), "s", "sid", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	app := fiber.New()
	app.Get("/x", middleware.AuthMiddleware(testSecret), func(c *fiber.Ctx) error { return c.SendString("ok") })
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 401 {
		t.Fatalf("staff token opened a member route: %d", resp.StatusCode)
	}
}

// ─── Invites ─────────────────────────────────────────────────────────────────

func (h *harness) invite(t *testing.T, email, roleKey string, life time.Duration) string {
	t.Helper()
	role, err := h.repo.RoleByID(context.Background(), roleKey)
	if err != nil || role == nil {
		t.Fatalf("role %s: %v", roleKey, err)
	}
	token, _ := newInviteToken()
	if _, err := h.repo.CreateInvite(context.Background(), email, "New Person", role.ID, hashToken(token), "", time.Now().Add(life)); err != nil {
		t.Fatal(err)
	}
	return token
}

func TestJoinFromInvite(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	token := h.invite(t, "new@example.test", access.RoleKYCAgent, InviteLife)

	info, err := h.auth.CheckInvite(ctx, token)
	if err != nil || info.Email != "new@example.test" || info.RoleName == "" {
		t.Fatalf("check: %+v %v", info, err)
	}
	id, err := h.auth.StartJoin(ctx, token, "+91 90000 00012")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.auth.VerifySMS(ctx, id, h.sms.last("9000000012"), Client{}); err != nil {
		t.Fatal(err)
	}
	res, err := h.auth.VerifyEmail(ctx, id, h.mail.codes["new@example.test"], Client{IP: "5.6.7.8"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Staff == nil || res.staffToken == "" {
		t.Fatalf("join result %+v", res)
	}
	uid := h.accounts.byMobile["9000000012"]
	m, _ := h.repo.MemberByUserID(ctx, uid)
	if m == nil || m.RoleKey != access.RoleKYCAgent || m.Status != "active" || m.Email != "new@example.test" || m.Mobile != "9000000012" {
		t.Fatalf("member %+v", m)
	}
	// The admin role was added only once the staff row existed
	if len(h.accounts.grantSawStaffRow) != 1 || !h.accounts.grantSawStaffRow[0] || !h.accounts.admins[uid] {
		t.Fatalf("grant order %v", h.accounts.grantSawStaffRow)
	}
	// The link works once
	_, err = h.auth.CheckInvite(ctx, token)
	wantCode(t, err, "INVITE_INVALID")
	_, err = h.auth.StartJoin(ctx, token, "9000000013")
	wantCode(t, err, "INVITE_INVALID")
	var n int64
	h.pg.DB.Raw(`SELECT count(*) FROM audit_log WHERE action = 'staff.invite_accept' AND staff_id = ?`, m.ID).Scan(&n)
	if n != 1 {
		t.Fatalf("audit rows: %d", n)
	}
	// No new-device alert for a join
	if len(h.mail.notices) != 0 {
		t.Fatalf("notices %+v", h.mail.notices)
	}
}

func TestExpiredOrCancelledInviteFails(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	expired := h.invite(t, "late@example.test", access.RoleFinance, -time.Minute)
	_, err := h.auth.CheckInvite(ctx, expired)
	wantCode(t, err, "INVITE_INVALID")
	_, err = h.auth.CheckInvite(ctx, "not-a-real-token")
	wantCode(t, err, "INVITE_INVALID")

	// Cancelled between the SMS and the email code: the join fails and adds nobody
	token := h.invite(t, "gone@example.test", access.RoleFinance, InviteLife)
	id, err := h.auth.StartJoin(ctx, token, "9000000014")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.auth.VerifySMS(ctx, id, h.sms.last("9000000014"), Client{}); err != nil {
		t.Fatal(err)
	}
	inv, _ := h.repo.InviteByToken(ctx, hashToken(token))
	if ok, err := h.repo.RevokeInvite(ctx, inv.ID); err != nil || !ok {
		t.Fatalf("revoke: %v", err)
	}
	_, err = h.auth.VerifyEmail(ctx, id, h.mail.codes["gone@example.test"], Client{})
	wantCode(t, err, "INVITE_INVALID")
	var n int64
	h.pg.DB.Raw(`SELECT count(*) FROM staff WHERE email = 'gone@example.test'`).Scan(&n)
	if n != 0 || len(h.accounts.grantSawStaffRow) != 0 {
		t.Fatalf("a cancelled invite added staff (%d) or an admin role", n)
	}
	// Stored tokens are hashes only
	var stored int64
	h.pg.DB.Raw(`SELECT count(*) FROM staff_invites WHERE token_hash = ?`, token).Scan(&stored)
	if stored != 0 {
		t.Fatal("a raw token is stored")
	}
}

func TestJoinRefusesSomeoneAlreadyOnTheTeam(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.member(t, access.RoleFinance, "9000000015", "fin@example.test")
	token := h.invite(t, "again@example.test", access.RoleSuperAdmin, InviteLife)
	_, err := h.auth.StartJoin(ctx, token, "9000000015")
	wantCode(t, err, "ALREADY_STAFF")
}

// ─── Rules ───────────────────────────────────────────────────────────────────

func TestNobodyGivesMoreThanTheyHave(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	roles, err := h.repo.Roles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]*Role{}
	for i := range roles {
		byKey[roles[i].Key] = &roles[i]
	}
	ops := access.Grant{StaffID: "ops", RoleKey: access.RoleOpsManager, Perms: byKey[access.RoleOpsManager].Perms}
	if err := canGive(ops, byKey[access.RoleSuperAdmin]); !errors.Is(err, errSuperOnly) {
		t.Fatalf("ops gave super admin: %v", err)
	}
	if err := canGive(ops, byKey[access.RoleFinance]); !errors.Is(err, errAboveYou) {
		t.Fatalf("ops gave finance (bank.reveal): %v", err)
	}
	if err := canGive(ops, byKey[access.RoleSupportAgent]); err != nil {
		t.Fatalf("ops can't give support: %v", err)
	}
	super := access.Grant{StaffID: "super", RoleKey: access.RoleSuperAdmin}
	if err := canGive(super, byKey[access.RoleSuperAdmin]); err != nil {
		t.Fatalf("super can't give super: %v", err)
	}

	api := &ManageApi{repo: h.repo}
	me := h.member(t, access.RoleSuperAdmin, "9000000016", "me@example.test")
	self := access.Grant{StaffID: me.ID, RoleKey: access.RoleSuperAdmin}
	if err := api.canManage(ctx, self, me); !errors.Is(err, errSelf) {
		t.Fatalf("managed self: %v", err)
	}
	if err := api.canManage(ctx, ops, me); !errors.Is(err, errSuperOnly) {
		t.Fatalf("ops managed a super admin: %v", err)
	}
}

func TestLastSuperAdminStays(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	a := h.member(t, access.RoleSuperAdmin, "9000000017", "a@example.test")
	support, _ := h.repo.RoleByID(ctx, access.RoleSupportAgent)
	if err := h.repo.SetStatus(ctx, a, "disabled"); !errors.Is(err, errLastSuperAdmin) {
		t.Fatalf("disabled the last super admin: %v", err)
	}
	if err := h.repo.SetRole(ctx, a, support); !errors.Is(err, errLastSuperAdmin) {
		t.Fatalf("demoted the last super admin: %v", err)
	}
	b := h.member(t, access.RoleSuperAdmin, "9000000018", "b@example.test")
	if err := h.repo.SetStatus(ctx, b, "disabled"); err != nil {
		t.Fatalf("with two, one can go: %v", err)
	}
	if err := h.repo.SetStatus(ctx, a, "disabled"); !errors.Is(err, errLastSuperAdmin) {
		t.Fatalf("now a is last: %v", err)
	}
}

func TestSwitchNeedsEveryoneReady(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.member(t, access.RoleSuperAdmin, "9000000019", "")
	ready := h.member(t, access.RoleSuperAdmin, "9000000020", "r@example.test")
	h.pg.DB.Exec(`UPDATE staff SET last_login_at = now() WHERE id = ?`, ready.ID)
	notReady, err := h.repo.NotReady(ctx)
	if err != nil || len(notReady) != 1 || notReady[0].ID == ready.ID {
		t.Fatalf("not ready %+v %v", notReady, err)
	}
}
