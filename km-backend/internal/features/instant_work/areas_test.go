package instant_work

import (
	"testing"

	"km-backend/internal/common/apperr"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

var launchAreas = []ServiceArea{
	{Code: "mumbai", Name: "Mumbai", Lat: 19.076, Lng: 72.8777, RadiusKm: 40},
	{Code: "pune", Name: "Pune", Lat: 18.5204, Lng: 73.8567, RadiusKm: 25},
}

func TestAreaFor(t *testing.T) {
	cases := []struct {
		name     string
		lat, lng float64
		want     string
		ok       bool
	}{
		{"Andheri", 19.1197, 72.8468, "mumbai", true},
		{"Thane", 19.2183, 72.9781, "mumbai", true},
		{"Navi Mumbai (Vashi)", 19.0771, 72.9986, "mumbai", true},
		{"Hinjewadi", 18.5913, 73.7389, "pune", true},
		{"Pimpri", 18.6298, 73.7997, "pune", true},
		{"Nagpur", 21.1458, 79.0882, "", false},
		{"Lonavala, between the two", 18.7546, 73.4062, "", false},
	}
	for _, c := range cases {
		got, ok := areaFor(launchAreas, c.lat, c.lng)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: got %q %v, want %q %v", c.name, got, ok, c.want, c.ok)
		}
	}
	if _, ok := areaFor(nil, 21.1458, 79.0882); !ok {
		t.Error("with no areas set up, every place must be allowed")
	}
}

func TestDistanceKm(t *testing.T) {
	// Mumbai centre to Pune centre is about 120 km in a straight line
	if d := distanceKm(19.076, 72.8777, 18.5204, 73.8567); d < 115 || d > 125 {
		t.Fatalf("Mumbai to Pune: %.1f km", d)
	}
}

func TestBookingOutsideAreasRefused(t *testing.T) {
	e := setup(t)
	e.exec(t, `INSERT INTO instant_service_areas (code, name, lat, lng, radius_km, sort_order) VALUES
		('mumbai', 'Mumbai', 19.076, 72.8777, 40, 1), ('pune', 'Pune', 18.5204, 73.8567, 25, 2)`)
	hirer := primitive.NewObjectID()

	// Nagpur: refused for the area, before the wallet is looked at
	_, err := e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{Skill: "dishwashing", Lat: 21.1458, Lng: 79.0882, Address: "Sitabuldi"})
	if apperr.CodeOf(err) != "INSTANT_AREA_NOT_SERVED" {
		t.Fatalf("Nagpur booking: got %v, want INSTANT_AREA_NOT_SERVED", err)
	}
	// Andheri: past the area check (stops at the empty wallet)
	_, err = e.svc.CreateSpotJob(e.ctx, hirer, CreateInstantJobRequest{Skill: "dishwashing", Lat: 19.1197, Lng: 72.8468, Address: "Andheri"})
	if apperr.CodeOf(err) != "INSTANT_WALLET_LOW" {
		t.Fatalf("Andheri booking: got %v, want INSTANT_WALLET_LOW", err)
	}

	lat, lng := 18.5913, 73.7389
	check, err := e.svc.CheckArea(e.ctx, &lat, &lng)
	if err != nil {
		t.Fatal(err)
	}
	if len(check.Areas) != 2 || check.Served == nil || !*check.Served || check.Area != "pune" {
		t.Fatalf("Hinjewadi check: %+v", check)
	}
	// An area switched off no longer counts
	e.exec(t, `UPDATE instant_service_areas SET active = false WHERE code = 'pune'`)
	if check, _ = e.svc.CheckArea(e.ctx, &lat, &lng); check.Served == nil || *check.Served {
		t.Fatalf("Pune switched off: %+v", check)
	}
}
