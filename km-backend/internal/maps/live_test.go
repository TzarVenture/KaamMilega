package maps

import (
	"context"
	"os"
	"testing"

	"km-backend/internal/config"

	"github.com/joho/godotenv"
)

// TestMapsLive calls the real Google services with the key in .env (a few billed calls). It
// runs only when asked:
//
//	KM_MAPS_LIVE=1 go test ./internal/maps -run TestMapsLive -v
func TestMapsLive(t *testing.T) {
	if os.Getenv("KM_MAPS_LIVE") != "1" {
		t.Skip("set KM_MAPS_LIVE=1 to test against Google Maps")
	}
	godotenv.Load("../../.env")
	cfg, _ := config.LoadConfig()
	cfg.MapsEnabled = true
	s := NewService(cfg)
	if !s.Enabled() {
		t.Fatal("GOOGLE_MAPS_SERVER_KEY is not set")
	}
	ctx := context.Background()
	session := "kmlivetest-0001"

	list, err := s.Autocomplete(ctx, "Andheri station", session, "en", &LatLng{19.07, 72.87})
	if err != nil || len(list) == 0 {
		t.Fatalf("autocomplete: %v (%d)", err, len(list))
	}
	t.Logf("autocomplete: %s", list[0].Text)
	p, err := s.Place(ctx, list[0].PlaceID, session, "en")
	if err != nil {
		t.Fatalf("place: %v", err)
	}
	t.Logf("place: %s (%.4f, %.4f)", p.Address, p.Lat, p.Lng)

	if g, err := s.Geocode(ctx, "Thane station", "en"); err != nil {
		t.Errorf("geocode: %v", err)
	} else {
		t.Logf("geocode: %s", g.Address)
	}
	if r, err := s.Reverse(ctx, LatLng{19.076, 72.8777}, "hi"); err != nil {
		t.Errorf("reverse: %v", err)
	} else {
		t.Logf("reverse (hi): %s", r.Address)
	}
	to := LatLng{19.2183, 72.9781}
	r, err := s.Route(ctx, LatLng{19.076, 72.8777}, to, ModeTwoWheeler)
	if err != nil {
		t.Fatalf("route: %v", err)
	}
	if r.Polyline == "" {
		t.Fatal("route: no road line (routes.polyline.encodedPolyline)")
	}
	t.Logf("route: %.1f km, %d min, road line %d chars", r.Km(), r.Minutes(), len(r.Polyline))

	// Route Matrix, or one-by-one if Google still refuses it
	times, err := s.TravelTimes(ctx, []LatLng{{19.10, 72.85}, {19.12, 72.90}}, to, ModeTwoWheeler)
	if err != nil {
		t.Fatalf("travel times: %v", err)
	}
	for i, tt := range times {
		if tt == nil {
			t.Errorf("travel time %d missing", i)
			continue
		}
		t.Logf("travel time %d: %.1f km, %d min", i, tt.Km(), tt.Minutes())
	}
}
