package city

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"km-backend/internal/config"
	"km-backend/internal/database"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// testDB is an empty throwaway database on a local MongoDB server
func testDB(t *testing.T) *database.MongodbDB {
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
	db := client.Database("km_city_test")
	if err := db.Drop(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Drop(context.Background())
		_ = client.Disconnect(context.Background())
	})
	return &database.MongodbDB{Client: client, Config: &config.Config{}, DB: db}
}

// addCity stores a city the way the live list has it, with no cluster, coverage or aliases
func addCity(t *testing.T, db *database.MongodbDB, name, state string, extra bson.M) primitive.ObjectID {
	t.Helper()
	doc := bson.M{"name": name, "state": state, "country": "India", "active": true, "created_at": time.Now()}
	for k, v := range extra {
		doc[k] = v
	}
	res, err := db.DB.Collection("cities").InsertOne(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	return res.InsertedID.(primitive.ObjectID)
}

func TestClientListIsComplete(t *testing.T) {
	markets, err := ClientLocations()
	if err != nil {
		t.Fatal(err)
	}
	// Counted by hand in the client's list of 16 Dec 2026
	want := map[string]int{"Delhi NCR": 22, "Noida": 175, "Greater Noida": 43, "Gurugram": 44, "Manesar": 36, "Faridabad": 32,
		"Bhiwadi": 21, "Neemrana": 15, "Bhiwandi": 28, "Mumbai": 41, "Pune": 32, "Ahmedabad": 25, "Vadodara": 22}
	if len(markets) != 13 {
		t.Fatalf("%d markets, want 13", len(markets))
	}
	for _, m := range markets {
		if len(m.Areas) != want[m.Name] {
			t.Errorf("%s: %d areas, want %d", m.Name, len(m.Areas), want[m.Name])
		}
		if (m.Cluster != "north" && m.Cluster != "west") || m.Coverage == "" || m.State == "" {
			t.Errorf("%s: cluster %q, coverage %q, state %q", m.Name, m.Cluster, m.Coverage, m.State)
		}
	}
}

func TestLoadClientLocations(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	mumbai := addCity(t, db, "Mumbai ", "Maharashtra", bson.M{"image_url": "https://x/m.webp"})
	gurgaon := addCity(t, db, "Gurgaon", "Haryana", nil)
	newDelhi := addCity(t, db, "New Delhi", "Delhi", nil)
	thane := addCity(t, db, "Thane", "Maharashtra", nil)
	addCity(t, db, "Chennai", "Tamil Nadu", nil)

	// A dry run says what would change and changes nothing
	plan, err := LoadClientLocations(ctx, db.DB, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Added) != 10 || len(plan.Reused) != 3 || len(plan.TurnedOff) != 2 || plan.AreasAdded != 536 {
		t.Fatalf("dry run: %+v", plan)
	}
	if n, _ := db.DB.Collection("cities").CountDocuments(ctx, bson.M{}); n != 5 {
		t.Fatalf("a dry run wrote cities: %d", n)
	}

	done, err := LoadClientLocations(ctx, db.DB, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(done.Added) != 10 || done.AreasAdded != 536 {
		t.Fatalf("load: %+v", done)
	}
	repo := NewCityRepository(db)
	active, total, err := repo.FindCities(ctx, CityFilter{ActiveOnly: true})
	if err != nil || total != 13 || len(active) != 13 {
		t.Fatalf("active cities: %d (total %d) %v", len(active), total, err)
	}
	for id, want := range map[primitive.ObjectID]string{mumbai: "Mumbai", gurgaon: "Gurugram", newDelhi: "Delhi NCR"} {
		c, err := repo.FindByID(ctx, id.Hex())
		if err != nil || c == nil || c.Name != want || !c.Active {
			t.Errorf("reused city %s: %+v %v", want, c, err)
		}
	}
	if c, _ := repo.FindByID(ctx, thane.Hex()); c == nil || c.Active || c.Name != "Thane" {
		t.Errorf("Thane must stay, switched off: %+v", c)
	}
	if c, _ := repo.FindByID(ctx, gurgaon.Hex()); c.Cluster != "north" || c.Coverage != "Corporate + industrial" {
		t.Errorf("Gurugram cluster and coverage: %+v", c)
	}
	var raw bson.M
	_ = db.DB.Collection("cities").FindOne(ctx, bson.M{"_id": mumbai}).Decode(&raw)
	if raw["image_url"] != "https://x/m.webp" {
		t.Errorf("the load lost a field of Mumbai: %v", raw)
	}

	// An admin renames one area and switches another off; a second load keeps both and adds nothing
	areas := NewAreaRepository(db)
	list, err := areas.List(ctx, gurgaon, AreaFilter{})
	if err != nil || len(list) != 44 || list[0].Name != "Udyog Vihar Phase I" {
		t.Fatalf("Gurugram areas: %d %v", len(list), err)
	}
	name, off := "Udyog Vihar 1", false
	if _, err := areas.Update(ctx, list[0].ID, AreaChange{Name: &name}); err != nil {
		t.Fatal(err)
	}
	if _, err := areas.Update(ctx, list[1].ID, AreaChange{Active: &off}); err != nil {
		t.Fatal(err)
	}
	again, err := LoadClientLocations(ctx, db.DB, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Added) != 0 || len(again.Reused) != 13 || len(again.TurnedOff) != 0 || again.AreasAdded != 0 {
		t.Fatalf("second load: %+v", again)
	}
	list, _ = areas.List(ctx, gurgaon, AreaFilter{})
	if len(list) != 44 || list[0].Name != "Udyog Vihar 1" || list[1].Active {
		t.Fatalf("the second load undid admin edits: %d %+v %+v", len(list), list[0], list[1])
	}
}

func TestBackupKeepsEveryField(t *testing.T) {
	db := testDB(t)
	addCity(t, db, "Pune", "Maharashtra", bson.M{"landmark": "Hinjawadi"})
	addCity(t, db, "Surat", "Gujarat", nil)
	var out bytes.Buffer
	n, err := BackupCities(context.Background(), db.DB, &out)
	if err != nil || n != 2 {
		t.Fatalf("%d %v", n, err)
	}
	var back []bson.M
	if err := bson.UnmarshalExtJSON([]byte(`{"v":`+out.String()+`}`), false, &struct {
		V *[]bson.M `bson:"v"`
	}{&back}); err != nil {
		t.Fatal(err)
	}
	if len(back) != 2 || !strings.Contains(out.String(), "Hinjawadi") {
		t.Fatalf("backup: %s", out.String())
	}
}
