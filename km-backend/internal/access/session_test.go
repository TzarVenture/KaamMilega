package access

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "test-secret"

// staffWorld installs a session check that knows one live session, "live" (user u1, staff s1).
func staffWorld(t *testing.T) {
	t.Helper()
	SetStaffAuth(testSecret, func(_ context.Context, sid string) (StaffSession, error) {
		if sid == "live" {
			return StaffSession{ID: "live", StaffID: "s1", UserID: "u1"}, nil
		}
		return StaffSession{}, ErrStaffSessionEnded
	})
	t.Cleanup(func() { SetStaffAuth("", nil) })
}

func staffCookie(t *testing.T, userID, sid string) string {
	t.Helper()
	tok, err := IssueStaffToken(testSecret, userID, "s1", sid, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// memberToken is an ordinary member sign-in for u1 whose account still has the admin label.
func memberToken(t *testing.T) string {
	t.Helper()
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "u1", "roles": []string{"user", "admin"}, "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func cookie(name, value string) *http.Cookie { return &http.Cookie{Name: name, Value: value} }

func TestAdminRoutesAcceptOnlyTheStaffSession(t *testing.T) {
	w := newWorld(t)
	w.grants["u1"] = Grant{StaffID: "s1", RoleKey: RoleSuperAdmin}
	staffWorld(t)
	app := fiber.New()
	app.Get("/api/admin/x", StaffAuth(), RequirePermission(UsersView), func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"user": c.Locals("user_id")})
	})

	cases := []struct {
		name   string
		bearer string
		cookie string
		status int
		code   string
	}{
		{"member token with the admin label", memberToken(t), "", 401, "STAFF_SIGNIN_REQUIRED"},
		{"member cookie with the admin label", "", "", 401, "STAFF_SIGNIN_REQUIRED"},
		{"live staff session", "", staffCookie(t, "u1", "live"), 200, ""},
		{"live staff session next to a member token", memberToken(t), staffCookie(t, "u1", "live"), 200, ""},
		{"ended staff session", "", staffCookie(t, "u1", "gone"), 401, "STAFF_SESSION_ENDED"},
		{"staff cookie naming another account", "", staffCookie(t, "u2", "live"), 401, "STAFF_SESSION_ENDED"},
		{"forged staff cookie", "", "not-a-token", 401, "STAFF_SESSION_ENDED"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest("GET", "/api/admin/x", nil)
		if tc.bearer != "" {
			req.Header.Set("Authorization", "Bearer "+tc.bearer)
		}
		if tc.name == "member cookie with the admin label" {
			req.AddCookie(cookie("km_auth_token", memberToken(t)))
		}
		if tc.cookie != "" {
			req.AddCookie(cookie(StaffCookie, tc.cookie))
		}
		res, err := app.Test(req, -1)
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Code string `json:"code"`
			User string `json:"user"`
		}
		_ = json.NewDecoder(res.Body).Decode(&body)
		if res.StatusCode != tc.status || body.Code != tc.code {
			t.Errorf("%s: got %d %q, want %d %q", tc.name, res.StatusCode, body.Code, tc.status, tc.code)
		}
		if tc.status == 200 && body.User != "u1" {
			t.Errorf("%s: user_id = %q, want u1", tc.name, body.User)
		}
	}
}

func TestMemberOrStaffPicksTheSignInByPortal(t *testing.T) {
	w := newWorld(t)
	w.grants["u1"] = Grant{StaffID: "s1", RoleKey: RoleSuperAdmin}
	staffWorld(t)
	app := fiber.New()
	app.Get("/api/files/x", MemberOrStaff(testSecret), func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"staff": Allows(c, UsersView)})
	})
	check := func(name string, portal bool, staff bool, wantStatus int, wantStaff bool) {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/files/x", nil)
		req.Header.Set("Authorization", "Bearer "+memberToken(t))
		if portal {
			req.Header.Set("X-KM-Portal", "admin")
		}
		if staff {
			req.AddCookie(cookie(StaffCookie, staffCookie(t, "u1", "live")))
		}
		res, err := app.Test(req, -1)
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Staff bool `json:"staff"`
		}
		_ = json.NewDecoder(res.Body).Decode(&body)
		if res.StatusCode != wantStatus || body.Staff != wantStaff {
			t.Errorf("%s: got %d staff=%v, want %d staff=%v", name, res.StatusCode, body.Staff, wantStatus, wantStaff)
		}
	}
	// The member side never gets staff powers, even with a live staff cookie on the same browser
	check("member page, staff cookie present", false, true, 200, false)
	check("admin page, staff session", true, true, 200, true)
	check("admin page, member token only", true, false, 401, false)
}
