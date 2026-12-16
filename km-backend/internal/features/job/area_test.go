package job

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/database"
	"km-backend/internal/features/city"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type noApplicants struct{}

func (noApplicants) CountByJob(context.Context, string) (int, error) { return 0, nil }

type areaRig struct {
	t     *testing.T
	ctx   context.Context
	db    *mongo.Database
	svc   *JobService
	areas *city.AreaRepository
	boss  string
}

func newAreaRig(t *testing.T) *areaRig {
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
	db := client.Database("km_job_area_test")
	_ = db.Drop(ctx)
	t.Cleanup(func() { _ = db.Drop(context.Background()); _ = client.Disconnect(context.Background()) })
	mdb := &database.MongodbDB{Client: client, Config: &config.Config{}, DB: db}
	areas := city.NewAreaRepository(mdb)
	return &areaRig{t: t, ctx: ctx, db: db, areas: areas, boss: primitive.NewObjectID().Hex(),
		svc: NewJobService(NewJobRepository(mdb), city.NewCityRepository(mdb), areas, noApplicants{}, nil, nil)}
}

func (r *areaRig) city(name string, active bool, aliases ...string) string {
	r.t.Helper()
	res, err := r.db.Collection("cities").InsertOne(r.ctx, bson.M{"name": name, "active": active, "aliases": aliases})
	if err != nil {
		r.t.Fatal(err)
	}
	return res.InsertedID.(primitive.ObjectID).Hex()
}

func (r *areaRig) area(cityID, name string) string {
	r.t.Helper()
	id, _ := primitive.ObjectIDFromHex(cityID)
	a, err := r.areas.Add(r.ctx, id, name)
	if err != nil {
		r.t.Fatal(err)
	}
	return a.ID.Hex()
}

func (r *areaRig) req(title, cityID, areaID string) *CreateJobRequest {
	return &CreateJobRequest{Title: title, Description: strings.Repeat("Load and unload goods. ", 3), Company: "Acme", CityID: cityID, AreaID: areaID, JobType: "Full-time"}
}

func (r *areaRig) post(title, cityID, areaID string) *Job {
	r.t.Helper()
	j, err := r.svc.CreateJob(r.ctx, r.req(title, cityID, areaID), r.boss)
	if err != nil {
		r.t.Fatalf("%s: %v", title, err)
	}
	return j
}

func (r *areaRig) find(f JobFilter) string {
	r.t.Helper()
	jobs, _, err := r.svc.GetAllJobs(r.ctx, f)
	if err != nil {
		r.t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, j := range jobs {
		seen[j.Title] = true
	}
	var out []string
	for _, title := range []string{"Packer", "Loader", "Driver", "Helper"} {
		if seen[title] {
			out = append(out, title)
		}
	}
	return strings.Join(out, ",")
}

func str(s string) *string { return &s }

func TestJobAreaMustBeInTheJobsCity(t *testing.T) {
	r := newAreaRig(t)
	noida, pune := r.city("Noida", true), r.city("Pune", true)
	sector1, chakan := r.area(noida, "Sector 1"), r.area(pune, "Chakan MIDC Phase I")

	j := r.post("Packer", noida, sector1)
	if j.AreaID == nil || j.AreaID.Hex() != sector1 || j.AreaName != "Sector 1" {
		t.Fatalf("saved area: %v %q", j.AreaID, j.AreaName)
	}
	if j := r.post("Loader", noida, ""); j.AreaID != nil || j.AreaName != "" {
		t.Fatalf("the area is optional: %v %q", j.AreaID, j.AreaName)
	}
	for _, bad := range []string{chakan, primitive.NewObjectID().Hex(), "junk"} {
		if _, err := r.svc.CreateJob(r.ctx, r.req("Driver", noida, bad), r.boss); apperr.CodeOf(err) != "JOB_AREA_INVALID" {
			t.Errorf("area %s in Noida: %v", bad, err)
		}
	}
	off := false
	id, _ := primitive.ObjectIDFromHex(sector1)
	if _, err := r.areas.Update(r.ctx, id, city.AreaChange{Active: &off}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.CreateJob(r.ctx, r.req("Driver", noida, sector1), r.boss); apperr.CodeOf(err) != "JOB_AREA_INVALID" {
		t.Errorf("switched-off area: %v", err)
	}
	// The job that already has it can still be edited and reposted
	if _, err := r.svc.UpdateJob(r.ctx, j.ID.Hex(), &UpdateJobRequest{Title: "Packer two", CityID: noida, AreaID: str(sector1)}); err != nil {
		t.Errorf("editing a job in a switched-off area: %v", err)
	}
}

func TestEditingAJobsArea(t *testing.T) {
	r := newAreaRig(t)
	noida, pune := r.city("Noida", true), r.city("Pune", true)
	s1, s2, chakan := r.area(noida, "Sector 1"), r.area(noida, "Sector 2"), r.area(pune, "Chakan")
	id := r.post("Packer", noida, s1).ID.Hex()

	edit := func(req UpdateJobRequest) *Job {
		t.Helper()
		j, err := r.svc.UpdateJob(r.ctx, id, &req)
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	if j := edit(UpdateJobRequest{Title: "Packer new"}); j.AreaName != "Sector 1" {
		t.Errorf("an edit without an area keeps it: %q", j.AreaName)
	}
	if j := edit(UpdateJobRequest{AreaID: str(s2)}); j.AreaName != "Sector 2" || j.AreaID.Hex() != s2 {
		t.Errorf("changed area: %+v", j.AreaName)
	}
	if _, err := r.svc.UpdateJob(r.ctx, id, &UpdateJobRequest{AreaID: str(chakan)}); apperr.CodeOf(err) != "JOB_AREA_INVALID" {
		t.Errorf("another city's area: %v", err)
	}
	if j := edit(UpdateJobRequest{CityID: pune}); j.AreaID != nil || j.AreaName != "" {
		t.Errorf("moving city drops the old area: %v %q", j.AreaID, j.AreaName)
	}
	if j := edit(UpdateJobRequest{AreaID: str(chakan)}); j.AreaName != "Chakan" {
		t.Errorf("area in the new city: %q", j.AreaName)
	}
	if j, err := r.svc.Duplicate(r.ctx, id, r.boss); err != nil || j.AreaName != "Chakan" {
		t.Errorf("a copy keeps the area: %v %v", j, err)
	}
	if j := edit(UpdateJobRequest{AreaID: str("")}); j.AreaID != nil || j.AreaName != "" {
		t.Errorf("cleared area: %v %q", j.AreaID, j.AreaName)
	}
}

func TestSwitchedOffCity(t *testing.T) {
	r := newAreaRig(t)
	surat := r.city("Surat", true)
	old := r.post("Loader", surat, "")
	sid, _ := primitive.ObjectIDFromHex(surat)
	if _, err := r.db.Collection("cities").UpdateOne(r.ctx, bson.M{"_id": sid}, bson.M{"$set": bson.M{"active": false}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.CreateJob(r.ctx, r.req("Driver", surat, ""), r.boss); apperr.CodeOf(err) != "JOB_CITY_INVALID" {
		t.Errorf("a new job in a switched-off city: %v", err)
	}
	// The edit form sends the job's own city back
	if j, err := r.svc.UpdateJob(r.ctx, old.ID.Hex(), &UpdateJobRequest{Title: "Loader", CityID: surat}); err != nil || j.CityName != "Surat" {
		t.Errorf("editing the old job: %v %v", j, err)
	}
	if got := r.find(JobFilter{CityIDs: []string{"surat"}, PublicOnly: true}); got != "Loader" {
		t.Errorf("the old job is still found: %q", got)
	}
}

func TestJobSearchByAreaAndCityName(t *testing.T) {
	r := newAreaRig(t)
	noida, greater, gurugram := r.city("Noida", true), r.city("Greater Noida", true), r.city("Gurugram", true, "Gurgaon")
	s1, s2 := r.area(noida, "Sector 1"), r.area(noida, "Sector 2")
	r.post("Packer", noida, s1)
	r.post("Loader", noida, s2)
	r.post("Driver", greater, "")
	r.post("Helper", gurugram, r.area(gurugram, "Udyog Vihar Phase I"))

	for _, c := range []struct {
		name string
		f    JobFilter
		want string
	}{
		{"one area", JobFilter{AreaIDs: []string{s1}}, "Packer"},
		{"two areas", JobFilter{AreaIDs: []string{s1, s2}}, "Packer,Loader"},
		{"only junk ids finds nothing", JobFilter{AreaIDs: []string{"junk"}}, ""},
		{"city and area", JobFilter{CityIDs: []string{noida}, AreaIDs: []string{s2}}, "Loader"},
		{"Noida is not Greater Noida", JobFilter{CityIDs: []string{"Noida"}}, "Packer,Loader"},
		{"Greater Noida", JobFilter{CityIDs: []string{"greater noida"}}, "Driver"},
		{"old name of a city", JobFilter{CityIDs: []string{"Gurgaon"}}, "Helper"},
		{"area typed in the city box", JobFilter{CityIDs: []string{"udyog vihar"}}, "Helper"},
		{"area typed in the search box", JobFilter{Search: "sector 2"}, "Loader"},
	} {
		if got := r.find(c.f); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
