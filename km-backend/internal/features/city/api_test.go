package city

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"km-backend/internal/access"
	"km-backend/internal/config"
	"km-backend/internal/database"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const testSecret = "city-test-secret"

// site is the city API with a catalogue editor ("editor") and a support agent who may not edit ("agent")
type site struct {
	t     *testing.T
	db    *database.MongodbDB
	app   *fiber.App
	audit []access.Entry
}

func newSite(t *testing.T) *site {
	s := &site{t: t, db: testDB(t), app: fiber.New()}
	access.SetResolver(func(_ context.Context, userID string) (access.Grant, error) {
		g := access.Grant{StaffID: userID, RoleKey: access.RoleSupportAgent}
		if userID == "editor" {
			g.Perms = []access.Permission{access.CatalogManage}
		}
		return g, nil
	})
	access.SetAuditWriter(func(_ context.Context, e access.Entry) error { s.audit = append(s.audit, e); return nil })
	t.Cleanup(func() { access.SetResolver(nil); access.SetAuditWriter(nil) })
	areas := NewAreaRepository(s.db)
	// The unique index is built in the background; these tests need it now
	if _, err := areas.coll.Indexes().CreateMany(context.Background(), areaIndexes); err != nil {
		t.Fatal(err)
	}
	NewCityApi(NewCityController(NewCityService(NewCityRepository(s.db)), areas, &config.Config{JWTSecret: testSecret})).Setup(s.app)
	return s
}

// do sends a request as user ("" is signed out) and decodes the JSON answer
func (s *site) do(user, method, path, body string) (int, map[string]any) {
	s.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if user != "" {
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": user, "roles": []string{"admin"}, "exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte(testSecret))
		if err != nil {
			s.t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	res, err := s.app.Test(req, -1)
	if err != nil {
		s.t.Fatal(err)
	}
	out := map[string]any{}
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func names(out map[string]any) string {
	var n []string
	list, _ := out["data"].([]any)
	for _, v := range list {
		n = append(n, v.(map[string]any)["name"].(string))
	}
	return strings.Join(n, ",")
}

func TestPublicCityListHidesSwitchedOffCitiesAndClusters(t *testing.T) {
	s := newSite(t)
	pune := addCity(t, s.db, "Pune", "Maharashtra", bson.M{"cluster": "west", "coverage": "Manufacturing"})
	addCity(t, s.db, "Surat", "Gujarat", bson.M{"active": false})

	for _, path := range []string{"/api/cities", "/api/cities?active=true", "/api/cities?active=false"} {
		code, out := s.do("", "GET", path, "")
		if code != 200 || names(out) != "Pune" {
			t.Fatalf("%s: %d %q", path, code, names(out))
		}
		row := out["data"].([]any)[0].(map[string]any)
		if _, shown := row["cluster"]; shown || row["coverage"] != "Manufacturing" {
			t.Errorf("%s shows %v", path, row)
		}
	}
	if _, out := s.do("", "GET", "/api/cities/"+pune.Hex(), ""); out["name"] != "Pune" || out["cluster"] != nil {
		t.Errorf("one city: %v", out)
	}

	code, out := s.do("editor", "GET", "/api/admin/cities", "")
	if code != 200 || names(out) != "Pune,Surat" || out["data"].([]any)[0].(map[string]any)["cluster"] != "west" {
		t.Fatalf("admin list: %d %v", code, out)
	}
	if code, _ = s.do("", "GET", "/api/admin/cities", ""); code != 401 {
		t.Errorf("signed out admin list: %d", code)
	}
}

func TestAdminSetsClusterAndCoverage(t *testing.T) {
	s := newSite(t)
	id := addCity(t, s.db, "Pune", "Maharashtra", nil).Hex()
	if code, out := s.do("editor", "PATCH", "/api/cities/"+id, `{"cluster":"west","coverage":"IT"}`); code != 200 || out["cluster"] != "west" || out["coverage"] != "IT" {
		t.Fatalf("%d %v", code, out)
	}
	// Left out: kept. Empty: cleared.
	if _, out := s.do("editor", "PATCH", "/api/cities/"+id, `{"coverage":""}`); out["cluster"] != "west" || out["coverage"] != nil {
		t.Fatalf("%v", out)
	}
	if code, out := s.do("editor", "PATCH", "/api/cities/"+id, `{"cluster":"moon"}`); code != 400 || out["code"] != "CITY_CLUSTER_INVALID" {
		t.Fatalf("%d %v", code, out)
	}
	last := s.audit[len(s.audit)-1]
	if last.Action != "city.update" || last.TargetID != id || !strings.Contains(string(last.Before), `"coverage":"IT"`) {
		t.Fatalf("audit: %+v", last)
	}
}

func TestAreasAdminAndPublic(t *testing.T) {
	s := newSite(t)
	noida := addCity(t, s.db, "Noida", "Uttar Pradesh", nil).Hex()
	base := "/api/admin/cities/" + noida + "/areas"

	if code, _ := s.do("agent", "POST", base, `{"name":"Sector 1"}`); code != 403 {
		t.Fatalf("no permission: %d", code)
	}
	if n := len(s.audit); n != 1 || s.audit[0].Action != access.ActionDenied {
		t.Fatalf("denied attempt audit: %+v", s.audit)
	}
	code, first := s.do("editor", "POST", base, `{"name":"  Sector   1 "}`)
	if code != 201 || first["name"] != "Sector 1" || first["active"] != true {
		t.Fatalf("add: %d %v", code, first)
	}
	if added := s.audit[len(s.audit)-1]; added.Action != "area.create" || added.TargetID != first["id"] {
		t.Fatalf("add audit: %+v", added)
	}
	s.do("editor", "POST", base, `{"name":"Sector 2"}`)
	s.do("editor", "POST", base, `{"name":"Atta Market"}`)
	if code, out := s.do("editor", "POST", base, `{"name":"sector 1"}`); code != 400 || out["code"] != "AREA_EXISTS" {
		t.Errorf("same name again: %d %v", code, out)
	}
	if code, out := s.do("editor", "POST", base, `{"name":" "}`); code != 400 || out["code"] != "AREA_NAME_INVALID" {
		t.Errorf("empty name: %d %v", code, out)
	}
	if code, _ := s.do("editor", "POST", "/api/admin/cities/"+primitive.NewObjectID().Hex()+"/areas", `{"name":"X"}`); code != 404 {
		t.Errorf("unknown city: %d", code)
	}

	// Rename and switch off
	areaPath := "/api/admin/areas/" + first["id"].(string)
	if code, out := s.do("editor", "PATCH", areaPath, `{"name":"Sector 1A"}`); code != 200 || out["name"] != "Sector 1A" || out["active"] != true {
		t.Fatalf("rename: %d %v", code, out)
	}
	if code, _ := s.do("editor", "PATCH", areaPath, `{"active":false}`); code != 200 {
		t.Fatalf("switch off: %d", code)
	}
	last := s.audit[len(s.audit)-1]
	if last.Action != "area.update" || last.Permission != access.CatalogManage || last.TargetID != first["id"] ||
		!strings.Contains(string(last.Before), `"active":true`) || !strings.Contains(string(last.After), `"active":false`) {
		t.Fatalf("audit: %+v", last)
	}

	public := "/api/cities/" + noida + "/areas"
	if code, out := s.do("", "GET", public, ""); code != 200 || names(out) != "Sector 2,Atta Market" {
		t.Errorf("public list: %d %q", code, names(out))
	}
	if _, out := s.do("", "GET", public+"?search=SECTOR", ""); names(out) != "Sector 2" {
		t.Errorf("public search: %q", names(out))
	}
	if _, out := s.do("editor", "GET", base, ""); names(out) != "Sector 1A,Sector 2,Atta Market" {
		t.Errorf("admin list: %q", names(out))
	}
	if code, _ := s.do("", "GET", "/api/cities/nonsense/areas", ""); code != 404 {
		t.Errorf("bad city id: %d", code)
	}
}

func TestAreaRenameReachesProfilesAndCityRemovalIsRecorded(t *testing.T) {
	s := newSite(t)
	ctx := context.Background()
	city := addCity(t, s.db, "Gurugram", "Haryana", bson.M{"aliases": []string{"Gurgaon"}}).Hex()
	if _, out := s.do("", "GET", "/api/cities", ""); !strings.Contains(fmt.Sprint(out), "Gurgaon") {
		t.Errorf("public list should have the city's other names: %v", out)
	}
	_, area := s.do("editor", "POST", "/api/admin/cities/"+city+"/areas", `{"name":"Udyog Vihar"}`)
	id, _ := primitive.ObjectIDFromHex(area["id"].(string))
	users := s.db.DB.Collection("users")
	other := primitive.NewObjectID()
	if _, err := users.InsertOne(ctx, bson.M{"preferred_areas": []bson.M{{"area_id": other, "name": "Sector 1"}, {"area_id": id, "name": "Udyog Vihar"}}}); err != nil {
		t.Fatal(err)
	}
	if code, out := s.do("editor", "PATCH", "/api/admin/areas/"+id.Hex(), `{"name":"Udyog Vihar Phase 1"}`); code != 200 {
		t.Fatalf("rename: %d %v", code, out)
	}
	var u struct {
		Areas []struct {
			Name string `bson:"name"`
		} `bson:"preferred_areas"`
	}
	if err := users.FindOne(ctx, bson.M{}).Decode(&u); err != nil || len(u.Areas) != 2 || u.Areas[0].Name != "Sector 1" || u.Areas[1].Name != "Udyog Vihar Phase 1" {
		t.Errorf("profile after rename: %+v %v", u, err)
	}

	if code, _ := s.do("editor", "DELETE", "/api/cities/"+city, ""); code != 204 {
		t.Fatalf("remove: %d", code)
	}
	if last := s.audit[len(s.audit)-1]; last.Action != "city.delete" || last.TargetID != city {
		t.Errorf("remove audit: %+v", last)
	}
	if left, err := NewAreaRepository(s.db).FindActive(ctx, []primitive.ObjectID{id}); err != nil || len(left) != 0 {
		t.Errorf("areas of a removed city are still on: %v %v", left, err)
	}
}

func TestMatchName(t *testing.T) {
	db := testDB(t)
	noida := addCity(t, db, "Noida", "UP", nil)
	greater := addCity(t, db, "Greater Noida", "UP", nil)
	gurugram := addCity(t, db, "Gurugram", "Haryana", bson.M{"aliases": []string{"Gurgaon"}})
	addCity(t, db, "Noida Extension", "UP", bson.M{"active": false})
	repo := NewCityRepository(db)
	ctx := context.Background()

	m, err := repo.MatchName(ctx, " noida ")
	if err != nil || len(m.IDs) != 1 || m.IDs[0] != noida || len(m.Others) != 1 || m.Others[0] != greater {
		t.Errorf("noida: %+v %v", m, err)
	}
	if m, _ := repo.MatchName(ctx, "Gurgaon"); len(m.IDs) != 1 || m.IDs[0] != gurugram || strings.Join(m.Names, ",") != "Gurugram,Gurgaon" {
		t.Errorf("old name: %+v", m)
	}
	if m, _ := repo.MatchName(ctx, "Okhla"); len(m.IDs) != 0 || len(m.Others) != 0 {
		t.Errorf("not a city: %+v", m)
	}
}
