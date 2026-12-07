package maps

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"km-backend/internal/config"
)

const testKey = "test-key-123"

// fakeGoogle answers like Google, from the answers saved in testdata
type fakeGoogle struct {
	t        *testing.T
	calls    atomic.Int32
	matrix   atomic.Int32
	routes   atomic.Int32
	denyMtx  bool
	lastBody atomic.Value // string
}

func file(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (f *fakeGoogle) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.calls.Add(1)
	if r.Header.Get("X-Goog-Api-Key") != testKey {
		f.t.Errorf("%s: key header missing", r.URL.Path)
	}
	if strings.Contains(r.URL.String(), testKey) {
		f.t.Errorf("%s: key is in the URL", r.URL.Path)
	}
	if r.Header.Get("X-Goog-FieldMask") == "" {
		f.t.Errorf("%s: no field mask", r.URL.Path)
	}
	body, _ := io.ReadAll(r.Body)
	f.lastBody.Store(string(body))
	w.Header().Set("Content-Type", "application/json")
	p := r.URL.EscapedPath()
	switch {
	case p == "/v1/places:autocomplete":
		w.Write(file(f.t, "autocomplete.json"))
	case strings.HasPrefix(p, "/v1/places/ChIJinvalid"):
		w.WriteHeader(400)
		w.Write(file(f.t, "place_notfound.json"))
	case strings.HasPrefix(p, "/v1/places/"):
		w.Write(file(f.t, "place.json"))
	case strings.HasPrefix(p, "/v4beta/geocode/address/"):
		if strings.Contains(p, "nowhere") {
			w.Write(file(f.t, "geocode_empty.json"))
			return
		}
		w.Write(file(f.t, "geocode.json"))
	case strings.HasPrefix(p, "/v4beta/geocode/location/"):
		w.Write(file(f.t, "reverse.json"))
	case p == "/directions/v2:computeRoutes":
		f.routes.Add(1)
		w.Write(file(f.t, "routes.json"))
	case p == "/distanceMatrix/v2:computeRouteMatrix":
		f.matrix.Add(1)
		if f.denyMtx {
			w.WriteHeader(403)
			w.Write(file(f.t, "matrix_denied.json"))
			return
		}
		// Google leaves out zero values: the first origin has no originIndex
		w.Write([]byte(`[
			{"destinationIndex":0,"distanceMeters":1200,"duration":"240s","condition":"ROUTE_EXISTS"},
			{"originIndex":2,"condition":"ROUTE_NOT_FOUND"},
			{"originIndex":1,"distanceMeters":3400,"duration":"601s","condition":"ROUTE_EXISTS"}
		]`))
	default:
		f.t.Errorf("unexpected call %s", p)
		w.WriteHeader(404)
	}
}

func newTest(t *testing.T, dailyCap int) (*service, *fakeGoogle) {
	f := &fakeGoogle{t: t}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	at := endpoints{routes: srv.URL, places: srv.URL, geocode: srv.URL}
	return newService(newGoogleClient(testKey, at), dailyCap), f
}

var (
	mumbai = LatLng{19.076, 72.8777}
	thane  = LatLng{19.2183, 72.9781}
)

func TestOffWithoutSwitchOrKey(t *testing.T) {
	for _, cfg := range []*config.Config{
		{MapsEnabled: false, GoogleMapsServerKey: "x"},
		{MapsEnabled: true, GoogleMapsServerKey: "  "},
	} {
		s := NewService(cfg)
		if s.Enabled() {
			t.Fatalf("enabled with %+v", cfg)
		}
		if _, err := s.Route(context.Background(), mumbai, thane, ""); !errors.Is(err, ErrDisabled) {
			t.Fatalf("want ErrDisabled, got %v", err)
		}
		if _, err := s.TravelTimes(context.Background(), []LatLng{mumbai}, thane, ""); !errors.Is(err, ErrDisabled) {
			t.Fatalf("want ErrDisabled, got %v", err)
		}
	}
}

func TestAutocomplete(t *testing.T) {
	s, f := newTest(t, 0)
	got, err := s.Autocomplete(context.Background(), "  Andheri   station ", "0c4a2b9e-1111-4c3d-9e8f-123456789abc", "hi", &mumbai)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || got[0].PlaceID != "ChIJD3Zj-9PJ5zsRPXoYeDzhiNw" || got[0].MainText != "Andheri Station (W)" ||
		got[0].SecondaryText == "" || got[0].Text == "" {
		t.Fatalf("got %+v", got)
	}
	var body map[string]any
	json.Unmarshal([]byte(f.lastBody.Load().(string)), &body)
	if body["input"] != "Andheri station" || body["languageCode"] != "hi" || body["sessionToken"] == nil || body["locationBias"] == nil {
		t.Fatalf("request body %v", body)
	}

	for _, bad := range []string{"ab", strings.Repeat("a", maxSearchLength+1)} {
		if _, err := s.Autocomplete(context.Background(), bad, "", "en", nil); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%q: want ErrInvalid, got %v", bad, err)
		}
	}
	if _, err := s.Autocomplete(context.Background(), "Andheri", "bad token!", "en", nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad session: want ErrInvalid, got %v", err)
	}
}

func TestPlaceCachedAndNotFound(t *testing.T) {
	s, f := newTest(t, 0)
	for range 2 {
		p, err := s.Place(context.Background(), "ChIJD3Zj-9PJ5zsRPXoYeDzhiNw", "", "en")
		if err != nil {
			t.Fatal(err)
		}
		if p.Lat != 19.120523 || p.Lng != 72.845693 || !strings.Contains(p.Address, "Andheri") {
			t.Fatalf("got %+v", p)
		}
	}
	if n := f.calls.Load(); n != 1 {
		t.Fatalf("second lookup should come from the cache, made %d calls", n)
	}
	if _, err := s.Place(context.Background(), "ChIJinvalid000", "", "en"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if _, err := s.Place(context.Background(), "../../etc", "", "en"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
}

func TestGeocodeAndReverse(t *testing.T) {
	s, _ := newTest(t, 0)
	p, err := s.Geocode(context.Background(), "Thane station", "en")
	if err != nil || p.Lat != 19.1865548 || !strings.HasPrefix(p.Address, "Thane") {
		t.Fatalf("geocode %+v %v", p, err)
	}
	if _, err := s.Geocode(context.Background(), "nowhere at all", "en"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	r, err := s.Reverse(context.Background(), mumbai, "en")
	if err != nil || r.Locality != "Mumbai" || r.PostalCode != "400070" {
		t.Fatalf("reverse %+v %v", r, err)
	}
	if _, err := s.Reverse(context.Background(), LatLng{}, "en"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("0,0: want ErrInvalid, got %v", err)
	}
}

func TestRoute(t *testing.T) {
	s, f := newTest(t, 0)
	r, err := s.Route(context.Background(), mumbai, thane, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.DistanceMeters != 22735 || r.DurationSeconds != 2172 || r.Minutes() != 37 || r.Km() != 22.7 {
		t.Fatalf("got %+v (%d min, %.1f km)", r, r.Minutes(), r.Km())
	}
	if r.Polyline != "_p~iF~ps|U_ulLnnqC_mqNvxq`@" {
		t.Fatalf("road line %q", r.Polyline)
	}
	var body map[string]any
	json.Unmarshal([]byte(f.lastBody.Load().(string)), &body)
	if body["travelMode"] != ModeTwoWheeler {
		t.Fatalf("default mode: %v", body["travelMode"])
	}
	if _, ok := body["routingPreference"]; ok {
		t.Fatal("traffic-aware routing should not be asked for")
	}
}

func TestTravelTimesMatrix(t *testing.T) {
	s, f := newTest(t, 0)
	origins := []LatLng{mumbai, {19.1, 72.9}, {19.2, 72.95}}
	got, err := s.TravelTimes(context.Background(), origins, thane, "")
	if err != nil {
		t.Fatal(err)
	}
	if got[0] == nil || got[0].DurationSeconds != 240 || got[1] == nil || got[1].Minutes() != 11 || got[2] != nil {
		t.Fatalf("got %+v %+v %+v", got[0], got[1], got[2])
	}
	// Asked again within the cache time: no new Google call for the ones found
	before := f.calls.Load()
	if _, err := s.TravelTimes(context.Background(), origins[:2], thane, ""); err != nil {
		t.Fatal(err)
	}
	if f.calls.Load() != before {
		t.Fatal("cached travel times should not call Google")
	}
}

// A radar refresh caches matrix travel times, which have no road line. A route asked for the
// same trip right after must still come from Google with its line, not from that cache.
func TestRouteAfterTravelTimesKeepsRoadLine(t *testing.T) {
	s, f := newTest(t, 0)
	origins := []LatLng{mumbai, {19.1, 72.9}}
	if _, err := s.TravelTimes(context.Background(), origins, thane, ""); err != nil {
		t.Fatal(err)
	}
	r, err := s.Route(context.Background(), mumbai, thane, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Polyline == "" || f.routes.Load() != 1 {
		t.Fatalf("route %+v, routes asked %d", r, f.routes.Load())
	}
	// And a full route is good enough for the next radar refresh: no new Google call
	before := f.calls.Load()
	got, err := s.TravelTimes(context.Background(), []LatLng{mumbai}, thane, "")
	if err != nil || got[0] == nil || f.calls.Load() != before {
		t.Fatalf("travel time from cached route: %+v, %v, calls %d→%d", got, err, before, f.calls.Load())
	}
}

func TestTravelTimesFallsBackWhenMatrixRefused(t *testing.T) {
	s, f := newTest(t, 0)
	f.denyMtx = true
	origins := []LatLng{mumbai, {19.1, 72.9}}
	got, err := s.TravelTimes(context.Background(), origins, thane, "")
	if err != nil {
		t.Fatal(err)
	}
	if got[0] == nil || got[1] == nil || got[0].DurationSeconds != 2172 {
		t.Fatalf("got %+v %+v", got[0], got[1])
	}
	if f.matrix.Load() != 1 || f.routes.Load() != 2 {
		t.Fatalf("matrix %d routes %d", f.matrix.Load(), f.routes.Load())
	}
	// Refused once: the next lookups skip the matrix for a while
	s.cache = newTTLCache(10)
	if _, err := s.TravelTimes(context.Background(), origins, thane, ""); err != nil {
		t.Fatal(err)
	}
	if f.matrix.Load() != 1 {
		t.Fatalf("matrix asked again while refused: %d", f.matrix.Load())
	}
	// After the pause it tries the matrix again
	s.now = func() time.Time { return time.Now().Add(matrixOff + time.Minute) }
	s.cache = newTTLCache(10)
	s.TravelTimes(context.Background(), origins, thane, "")
	if f.matrix.Load() != 2 {
		t.Fatalf("matrix not retried after the pause: %d", f.matrix.Load())
	}
}

func TestDailyLimit(t *testing.T) {
	s, _ := newTest(t, 2)
	ctx := context.Background()
	if _, err := s.Route(ctx, mumbai, thane, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Route(ctx, mumbai, LatLng{19.3, 73.0}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Route(ctx, mumbai, LatLng{19.4, 73.1}, ""); !errors.Is(err, ErrDailyLimit) {
		t.Fatalf("want ErrDailyLimit, got %v", err)
	}
	// A new day (India time) starts a new count
	s.now = func() time.Time { return time.Now().Add(24 * time.Hour) }
	if _, err := s.Route(ctx, mumbai, LatLng{19.4, 73.1}, ""); err != nil {
		t.Fatal(err)
	}
}

func TestGoogleDownIsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte(`{"error":{"code":500,"message":"boom","status":"INTERNAL"}}`))
	}))
	defer srv.Close()
	s := newService(newGoogleClient(testKey, endpoints{routes: srv.URL, places: srv.URL, geocode: srv.URL}), 0)
	_, err := s.Route(context.Background(), mumbai, thane, "")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("want ErrUnavailable, got %v", err)
	}
	if strings.Contains(err.Error(), testKey) {
		t.Fatal("error shows the key")
	}
}

func TestCacheCap(t *testing.T) {
	c := newTTLCache(2)
	now := time.Now()
	c.put("a", 1, now.Add(time.Minute))
	c.put("b", 2, now.Add(time.Minute))
	c.put("c", 3, now.Add(time.Minute))
	if len(c.entries) > 2 {
		t.Fatalf("cache grew to %d", len(c.entries))
	}
	if v, ok := c.get("c", now); !ok || v != 3 {
		t.Fatal("newest entry lost")
	}
	if _, ok := c.get("c", now.Add(2*time.Minute)); ok {
		t.Fatal("expired entry returned")
	}
}
