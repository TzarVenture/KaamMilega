package instant_work

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"km-backend/internal/access"
	"km-backend/internal/common/apperr"
	"km-backend/internal/config"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// seedMarkets puts back what the three service-area migrations add (each test starts from empty tables)
func seedMarkets(t *testing.T, e *env) {
	t.Helper()
	for _, f := range []string{"20261207000002_instant_service_areas.sql", "20261209000001_instant_mumbai_vasai_virar.sql", "20261216000001_instant_client_markets.sql"} {
		body, err := os.ReadFile("../../../migrations/" + f)
		if err != nil {
			t.Fatal(err)
		}
		sql := string(body)
		if i := strings.Index(sql, "INSERT INTO app."); i >= 0 {
			sql = sql[i:]
		}
		e.exec(t, strings.ReplaceAll(sql, "app.", ""))
	}
}

func TestClientMarketsAreServed(t *testing.T) {
	e := setup(t)
	seedMarkets(t, e)
	for _, p := range []struct {
		place    string
		lat, lng float64
		want     string // "" = not served
	}{
		{"Noida Sector 62", 28.6280, 77.3649, "noida"},
		{"Noida Sector 168", 28.4905, 77.4480, "noida"},
		{"Greater Noida, Pari Chowk", 28.4650, 77.5100, "greater_noida"},
		{"Connaught Place", 28.6315, 77.2167, "delhi_ncr"},
		{"Bawana", 28.7990, 77.0330, "delhi_ncr"},
		{"Cyber City, Gurugram", 28.4950, 77.0890, "gurugram"},
		{"IMT Manesar", 28.3650, 76.9300, "manesar"},
		{"Ballabgarh", 28.3420, 77.3260, "faridabad"},
		{"Bhiwadi", 28.2100, 76.8600, "bhiwadi"},
		{"Neemrana", 27.9900, 76.3900, "neemrana"},
		{"Bhiwandi", 19.2967, 73.0631, "bhiwandi"},
		{"Thane", 19.2183, 72.9781, "mumbai"},
		{"Virar", 19.4559, 72.8114, "mumbai"},
		{"Chakan", 18.7600, 73.8600, "pune"},
		{"Sanand GIDC, Ahmedabad", 22.9920, 72.3810, "ahmedabad"},
		{"Makarpura, Vadodara", 22.2500, 73.1900, "vadodara"},
		{"Jaipur", 26.9124, 75.7873, ""},
		{"Nagpur", 21.1458, 79.0882, ""},
	} {
		check, err := e.svc.CheckArea(e.ctx, &p.lat, &p.lng)
		if err != nil {
			t.Fatal(err)
		}
		if len(check.Areas) != 13 {
			t.Fatalf("%d active areas, want 13", len(check.Areas))
		}
		if *check.Served != (p.want != "") || check.Area != p.want {
			t.Errorf("%s: served %v, area %q, want %q", p.place, *check.Served, check.Area, p.want)
		}
	}
	// A booking in Noida gets past the area check and stops at the empty wallet
	_, err := e.svc.CreateSpotJob(e.ctx, primitive.NewObjectID(), CreateInstantJobRequest{Skill: "dishwashing", Lat: 28.5355, Lng: 77.3910, Address: "Sector 18"})
	if apperr.CodeOf(err) != "INSTANT_WALLET_LOW" {
		t.Errorf("Noida booking: %v", err)
	}
}

func TestServiceAreasAdmin(t *testing.T) {
	e := setup(t)
	seedMarkets(t, e)
	var audit []access.Entry
	access.SetResolver(func(_ context.Context, userID string) (access.Grant, error) {
		g := access.Grant{StaffID: userID, RoleKey: access.RoleSupportAgent}
		if userID == "editor" {
			g.Perms = []access.Permission{access.CatalogManage}
		}
		return g, nil
	})
	access.SetAuditWriter(func(_ context.Context, en access.Entry) error { audit = append(audit, en); return nil })
	t.Cleanup(func() { access.SetResolver(nil); access.SetAuditWriter(nil) })
	app := fiber.New()
	NewInstantWorkApi(&InstantWorkController{service: e.svc}, &config.Config{JWTSecret: "areas-secret"}).Setup(app)
	do := func(user, method, path, body string) (int, map[string]any) {
		t.Helper()
		tok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": user, "roles": []string{"admin"}, "exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte("areas-secret"))
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok)
		res, err := app.Test(req, -1)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]any{}
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	const path = "/api/admin/instant/service-areas"

	if code, _ := do("agent", "PATCH", path+"/noida", `{"active":false}`); code != 403 {
		t.Fatalf("without the permission: %d", code)
	}
	code, out := do("editor", "PATCH", path+"/noida", `{"active":false,"radius_km":20}`)
	if code != 200 || out["active"] != false || out["radius_km"] != 20.0 || out["name"] != "Noida" {
		t.Fatalf("edit: %d %v", code, out)
	}
	last := audit[len(audit)-1]
	if last.Action != "service_area.update" || last.TargetID != "noida" || !strings.Contains(string(last.Before), `"radius_km":30`) || !strings.Contains(string(last.After), `"radius_km":20`) {
		t.Errorf("audit: %+v", last)
	}
	// The admin list still has it; the app's list doesn't
	if _, out := do("editor", "GET", path, ""); len(out["data"].([]any)) != 13 {
		t.Errorf("admin list: %v", out)
	}
	if check, _ := e.svc.CheckArea(e.ctx, nil, nil); len(check.Areas) != 12 {
		t.Errorf("app list: %d areas", len(check.Areas))
	}
	for body, want := range map[string]string{
		`{"radius_km":0}`: "SERVICE_AREA_INVALID", `{"radius_km":201}`: "SERVICE_AREA_INVALID", `{"name":"  "}`: "SERVICE_AREA_INVALID", `{"lat":95}`: "SERVICE_AREA_INVALID",
	} {
		if code, out := do("editor", "PATCH", path+"/noida", body); code != 400 || out["code"] != want {
			t.Errorf("%s: %d %v", body, code, out)
		}
	}
	if code, _ := do("editor", "PATCH", path+"/atlantis", `{"active":false}`); code != 404 {
		t.Errorf("unknown area: %d", code)
	}

	// With no active area bookings would be taken everywhere, so the last one can't be switched off
	e.exec(t, `UPDATE instant_service_areas SET active = (code = 'pune')`)
	if code, out := do("editor", "PATCH", path+"/pune", `{"active":false}`); code != 409 || out["code"] != "SERVICE_AREA_LAST" {
		t.Errorf("last active area: %d %v", code, out)
	}
	if code, _ := do("editor", "PATCH", path+"/pune", `{"radius_km":28}`); code != 200 {
		t.Errorf("editing the last active area: %d", code)
	}
}
