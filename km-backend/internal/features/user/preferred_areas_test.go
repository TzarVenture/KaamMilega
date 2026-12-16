package user

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"km-backend/internal/config"
	"km-backend/internal/database"
	"km-backend/internal/features/city"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type areaWorld struct {
	t     *testing.T
	db    *mongo.Database
	app   *fiber.App
	areas *city.AreaRepository
}

func newAreaWorld(t *testing.T) *areaWorld {
	t.Helper()
	uri := os.Getenv("WALLET_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("WALLET_TEST_MONGO_URI not set")
	}
	ctx := context.Background()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri).SetServerSelectionTimeout(5*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	db := client.Database("km_user_area_test")
	_ = db.Drop(ctx)
	t.Cleanup(func() { _ = db.Drop(context.Background()); _ = client.Disconnect(context.Background()) })
	mdb, cfg := &database.MongodbDB{Client: client, Config: &config.Config{}, DB: db}, &config.Config{JWTSecret: "area-secret"}
	w := &areaWorld{t: t, db: db, app: fiber.New(), areas: city.NewAreaRepository(mdb)}
	NewPreferredAreasApi(mdb, w.areas, cfg).Setup(w.app)
	NewTalentApi(mdb, cfg).Setup(w.app)
	return w
}

func (w *areaWorld) insert(coll string, doc bson.M) primitive.ObjectID {
	w.t.Helper()
	res, err := w.db.Collection(coll).InsertOne(context.Background(), doc)
	if err != nil {
		w.t.Fatal(err)
	}
	return res.InsertedID.(primitive.ObjectID)
}

func (w *areaWorld) worker(name string, more bson.M) primitive.ObjectID {
	doc := bson.M{"name": name, "roles": []string{RoleUser}, "skills": []string{"Packing"}, "account_status": "active", "updated_at": time.Now()}
	for k, v := range more {
		doc[k] = v
	}
	return w.insert("users", doc)
}

func (w *areaWorld) area(cityID primitive.ObjectID, name string) primitive.ObjectID {
	w.t.Helper()
	a, err := w.areas.Add(context.Background(), cityID, name)
	if err != nil {
		w.t.Fatal(err)
	}
	return a.ID
}

func (w *areaWorld) do(user primitive.ObjectID, role, method, path, body string) (int, map[string]any) {
	w.t.Helper()
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": user.Hex(), "roles": []string{role}, "exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte("area-secret"))
	if err != nil {
		w.t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	res, err := w.app.Test(req, -1)
	if err != nil {
		w.t.Fatal(err)
	}
	out := map[string]any{}
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestPreferredAreas(t *testing.T) {
	w := newAreaWorld(t)
	noida := w.insert("cities", bson.M{"name": "Noida", "active": true})
	s1, s2 := w.area(noida, "Sector 1"), w.area(noida, "Sector 2")
	me := w.worker("Asha", bson.M{"city": "Noida"})
	put := func(ids ...string) (int, map[string]any) {
		b, _ := json.Marshal(map[string]any{"area_ids": ids})
		return w.do(me, RoleUser, "PUT", "/api/user/preferred-areas", string(b))
	}

	code, out := put(s1.Hex(), s2.Hex(), s1.Hex())
	list, _ := out["preferred_areas"].([]any)
	if code != 200 || len(list) != 2 {
		t.Fatalf("save: %d %v", code, out)
	}
	first := list[0].(map[string]any)
	if first["area_id"] != s1.Hex() || first["name"] != "Sector 1" || first["city_id"] != noida.Hex() || first["city_name"] != "Noida" {
		t.Errorf("saved area: %v", first)
	}
	var u User
	if err := w.db.Collection("users").FindOne(context.Background(), bson.M{"_id": me}).Decode(&u); err != nil || u.City != "Noida" || len(u.PreferredAreas) != 2 {
		t.Errorf("profile after: city %q, %d areas, %v", u.City, len(u.PreferredAreas), err)
	}
	if u.PublicView().PreferredAreas != nil {
		t.Error("visitors must not see preferred areas")
	}

	for _, bad := range []string{"junk", primitive.NewObjectID().Hex()} {
		if code, out := put(s1.Hex(), bad); code != 400 || out["code"] != "PREFERRED_AREA_INVALID" {
			t.Errorf("area %q: %d %v", bad, code, out)
		}
	}
	// An area switched off later stays on the profiles that have it, but can't be picked anew
	off := false
	for _, id := range []primitive.ObjectID{s1, s2} {
		if _, err := w.areas.Update(context.Background(), id, city.AreaChange{Active: &off}); err != nil {
			t.Fatal(err)
		}
	}
	if code, out := put(s2.Hex()); code != 200 || len(out["preferred_areas"].([]any)) != 1 {
		t.Errorf("keeping a switched-off area: %d %v", code, out)
	}
	if code, _ := put(s1.Hex()); code != 400 {
		t.Errorf("picking a switched-off area: %d", code)
	}
	many := make([]string, MaxPreferredAreas+1)
	for i := range many {
		many[i] = primitive.NewObjectID().Hex()
	}
	if code, out := put(many...); code != 400 || out["code"] != "PREFERRED_AREAS_TOO_MANY" {
		t.Errorf("too many: %d %v", code, out)
	}
	if code, out := put(); code != 200 || len(out["preferred_areas"].([]any)) != 0 {
		t.Errorf("clearing: %d %v", code, out)
	}
}

func TestSuggestedCandidatesStartWithTheJobsArea(t *testing.T) {
	w := newAreaWorld(t)
	gurugram := w.insert("cities", bson.M{"name": "Gurugram", "aliases": []string{"Gurgaon"}, "active": true})
	udyog := w.area(gurugram, "Udyog Vihar Phase I")
	pref := []PreferredArea{{AreaID: udyog, Name: "Udyog Vihar Phase I", CityID: gurugram, CityName: "Gurugram"}}
	now := time.Now()
	w.worker("Far", bson.M{"city": "Chennai", "updated_at": now})
	w.worker("OldName", bson.M{"city": "Gurgaon", "updated_at": now.Add(-time.Hour)})
	w.worker("Area", bson.M{"city": "Rewari", "preferred_areas": pref, "updated_at": now.Add(-2 * time.Hour)})
	boss := primitive.NewObjectID()
	job := w.insert("jobs", bson.M{"title": "Packing", "recruiter_id": boss, "status": "Open", "city_id": gurugram, "city_name": "Gurugram",
		"area_id": udyog, "area_name": "Udyog Vihar Phase I", "requirements": []string{}})

	order := func(path string) string {
		code, out := w.do(boss, RoleRecruiter, "GET", path, "")
		if code != 200 {
			t.Fatalf("%s: %d %v", path, code, out)
		}
		var n []string
		for _, v := range out["items"].([]any) {
			n = append(n, v.(map[string]any)["name"].(string))
		}
		return strings.Join(n, ",")
	}
	if got := order("/api/recruiter/jobs/" + job.Hex() + "/suggested"); got != "Area,OldName,Far" {
		t.Errorf("suggested: %s", got)
	}
	if got := order("/api/recruiter/talent?city=Gurugram"); got != "OldName,Area" {
		t.Errorf("talent search by city: %s", got)
	}
}
