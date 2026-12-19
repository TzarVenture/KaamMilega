package middleware

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
)

// A member sign-in never carries admin powers, even when the account still has the admin label
// (stored or in an old token): those come only from a staff session.
func TestMemberSignInDropsTheAdminLabel(t *testing.T) {
	withLoader(t, map[string]SessionState{"stored": {Found: true, Roles: []string{"user", "admin"}}, "token": {Found: true}})
	app := fiber.New()
	app.Get("/x", AuthMiddleware(testSecret), RequireRole("admin"), func(c *fiber.Ctx) error { return c.SendString("ok") })
	app.Get("/opt", OptionalAuthMiddleware(testSecret), func(c *fiber.Ctx) error {
		if HasRole(c, "admin") {
			return c.SendStatus(418)
		}
		return c.SendString("ok")
	})
	old := claimsFor("token", 0)
	old["roles"] = []string{"user", "admin"}
	for name, tok := range map[string]string{
		"stored label": signToken(t, jwt.SigningMethodHS256, claimsFor("stored", 0)),
		"token label":  signToken(t, jwt.SigningMethodHS256, old),
	} {
		if got := request(t, app, "/x", tok); got != 403 {
			t.Errorf("%s: admin-only route got %d, want 403", name, got)
		}
		if got := request(t, app, "/opt", tok); got != 200 {
			t.Errorf("%s: optional sign-in kept the admin label (%d)", name, got)
		}
	}
}

// A request from the admin area never signs in as a member: member routes refuse it, public ones
// treat it as a guest.
func TestAdminPortalNeverUsesTheMemberSignIn(t *testing.T) {
	withLoader(t, map[string]SessionState{"u1": {Found: true, Roles: []string{"user"}}})
	app := fiber.New()
	app.Get("/member", AuthMiddleware(testSecret), func(c *fiber.Ctx) error { return c.SendString("ok") })
	app.Get("/public", OptionalAuthMiddleware(testSecret), func(c *fiber.Ctx) error {
		if c.Locals("user_id") != nil {
			return c.SendStatus(418)
		}
		return c.SendString("guest")
	})
	tok := signToken(t, jwt.SigningMethodHS256, claimsFor("u1", 0))
	for path, want := range map[string]int{"/member": 403, "/public": 200} {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set(PortalHeader, "admin")
		res, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != want {
			t.Errorf("%s from the admin area: %d, want %d", path, res.StatusCode, want)
		}
	}
	// Without the header the same token works as usual
	if got := request(t, app, "/member", tok); got != 200 {
		t.Fatalf("member request: %d", got)
	}
}
