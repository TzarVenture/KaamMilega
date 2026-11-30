package instant_work

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"km-backend/internal/config"
	"km-backend/internal/maps"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// fakeMaps stands in for Google
type fakeMaps struct {
	mu      sync.Mutex
	origins []maps.LatLng
	routes  int
	err     error
	place   *maps.Place
}

func (f *fakeMaps) Enabled() bool { return true }
func (f *fakeMaps) Autocomplete(context.Context, string, string, string, *maps.LatLng) ([]maps.Suggestion, error) {
	return nil, nil
}
func (f *fakeMaps) Place(context.Context, string, string, string) (*maps.Place, error) {
	return f.place, f.err
}
func (f *fakeMaps) Geocode(context.Context, string, string) (*maps.Place, error)     { return nil, nil }
func (f *fakeMaps) Reverse(context.Context, maps.LatLng, string) (*maps.Place, error) { return nil, nil }
func (f *fakeMaps) Route(_ context.Context, from, to maps.LatLng, _ string) (*maps.Route, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes++
	if f.err != nil {
		return nil, f.err
	}
	return &maps.Route{DistanceMeters: 4260, DurationSeconds: 610}, nil
}
func (f *fakeMaps) TravelTimes(_ context.Context, origins []maps.LatLng, _ maps.LatLng, _ string) ([]*maps.Route, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.origins = append([]maps.LatLng(nil), origins...)
	if f.err != nil {
		return nil, f.err
	}
	out := make([]*maps.Route, len(origins))
	for i := range origins {
		out[i] = &maps.Route{DistanceMeters: 1000 * (i + 1), DurationSeconds: 120 * (i + 1)}
	}
	return out, nil
}

// fakeRepo answers the two lookups these tests need
type fakeRepo struct {
	InstantWorkRepository
	workers []NearbyCandidateResult
	worker  *InstantWorker
}

func (r *fakeRepo) FindNearbyWorkers(context.Context, float64, float64, float64, string, int) ([]NearbyCandidateResult, error) {
	out := make([]NearbyCandidateResult, len(r.workers))
	for i, w := range r.workers {
		w.Location.Coordinates = append([]float64(nil), w.Location.Coordinates...)
		out[i] = w
	}
	return out, nil
}

func (r *fakeRepo) GetWorkerByUserID(context.Context, primitive.ObjectID) (*InstantWorker, error) {
	return r.worker, nil
}

func pt(lat, lng float64) GeoJSONPoint {
	return GeoJSONPoint{Type: "Point", Coordinates: []float64{lng, lat}}
}

func TestRadarEtaUsesTrueLocationsOfClosestFive(t *testing.T) {
	repo := &fakeRepo{}
	// Listed by rating, so the order isn't by distance; the 7th is the closest
	for i := 0; i < 7; i++ {
		repo.workers = append(repo.workers, NearbyCandidateResult{
			Name: "Worker Name", Location: pt(19.1+float64(i)*0.001, 72.85), DistanceMeters: float64(7000 - i*1000),
		})
	}
	fm := &fakeMaps{}
	s := &InstantWorkServiceImpl{repo: repo, maps: fm}
	got, err := s.GetNearbyCandidatesForRecruiter(context.Background(), 72.85, 19.1, 5, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(fm.origins) != radarEtaWorkers {
		t.Fatalf("asked Google for %d workers, want %d", len(fm.origins), radarEtaWorkers)
	}
	// Google got the true points (closest first), not the moved ones
	if fm.origins[0] != (maps.LatLng{Lat: 19.106, Lng: 72.85}) {
		t.Fatalf("first origin %+v", fm.origins[0])
	}
	withEta := 0
	for i, c := range got {
		if !c.IsMasked || c.Location.Coordinates[1] == repo.workers[i].Location.Coordinates[1] {
			t.Fatalf("worker %d location not moved", i)
		}
		if c.EtaMinutes != nil {
			withEta++
		}
	}
	if withEta != radarEtaWorkers || got[0].EtaMinutes != nil || got[6].EtaMinutes == nil || *got[6].EtaMinutes != 2 || *got[6].RoadDistanceKm != 1 {
		t.Fatalf("ETAs: %d set; closest %+v", withEta, got[6])
	}
}

func TestRadarWorksWhenGoogleFailsOrMapsOff(t *testing.T) {
	repo := &fakeRepo{workers: []NearbyCandidateResult{{Name: "A B", Location: pt(19.1, 72.85), DistanceMeters: 500}}}
	for _, s := range []*InstantWorkServiceImpl{
		{repo: repo, maps: &fakeMaps{err: maps.ErrUnavailable}},
		{repo: repo, maps: nil},
		{repo: repo, maps: maps.NewService(&config.Config{})},
	} {
		got, err := s.GetNearbyCandidatesForRecruiter(context.Background(), 72.85, 19.1, 5, "")
		if err != nil || len(got) != 1 || got[0].EtaMinutes != nil || !got[0].IsMasked {
			t.Fatalf("got %+v, %v", got, err)
		}
	}
}

func TestDispatchTakesPinFromPlace(t *testing.T) {
	fm := &fakeMaps{place: &maps.Place{PlaceID: "ChIJabcdefghij", Address: "Andheri West, Mumbai 400058", Lat: 19.1205, Lng: 72.8457}}
	s := &InstantWorkServiceImpl{maps: fm}
	ctx := context.Background()

	// The app's coordinates are replaced; the hirer's own address line (flat number etc.) is kept
	req, err := s.placeForJob(ctx, CreateInstantJobRequest{PlaceID: "ChIJabcdefghij", Lat: 1, Lng: 1, Address: "Flat 4, Sai Niwas"})
	if err != nil || req.Lat != 19.1205 || req.Lng != 72.8457 || req.Address != "Flat 4, Sai Niwas" {
		t.Fatalf("got %+v, %v", req, err)
	}
	// No address typed: the place's address is used
	req, _ = s.placeForJob(ctx, CreateInstantJobRequest{PlaceID: "ChIJabcdefghij"})
	if req.Address != "Andheri West, Mumbai 400058" {
		t.Fatalf("address %q", req.Address)
	}
	// A bad place id is the hirer's to fix
	fm.err = maps.ErrNotFound
	if _, err := s.placeForJob(ctx, CreateInstantJobRequest{PlaceID: "ChIJbadbadbad", Lat: 19.1, Lng: 72.8}); !errors.Is(err, ErrPlaceNotFound) {
		t.Fatalf("want ErrPlaceNotFound, got %v", err)
	}
	// Google down: fall back to the app's coordinates when it sent them
	fm.err = maps.ErrUnavailable
	req, err = s.placeForJob(ctx, CreateInstantJobRequest{PlaceID: "ChIJabcdefghij", Lat: 19.1, Lng: 72.8, Address: "Andheri"})
	if err != nil || req.Lat != 19.1 {
		t.Fatalf("fallback: %+v, %v", req, err)
	}
	if _, err := s.placeForJob(ctx, CreateInstantJobRequest{PlaceID: "ChIJabcdefghij"}); !errors.Is(err, maps.ErrUnavailable) {
		t.Fatalf("no fallback point: want ErrUnavailable, got %v", err)
	}
	// Without a place id (or with maps off) nothing changes
	plain := CreateInstantJobRequest{Lat: 19.1, Lng: 72.8, Address: "Andheri"}
	if got, _ := (&InstantWorkServiceImpl{}).placeForJob(ctx, CreateInstantJobRequest{PlaceID: "ChIJabcdefghij", Lat: 19.1, Lng: 72.8, Address: "Andheri"}); got.Lat != plain.Lat {
		t.Fatal("maps off changed the request")
	}
}

func TestWorkerEtaOnAcceptedJob(t *testing.T) {
	worker := primitive.NewObjectID()
	repo := &fakeRepo{worker: &InstantWorker{Location: pt(19.1, 72.85), LastPingAt: time.Now()}}
	fm := &fakeMaps{}
	s := &InstantWorkServiceImpl{repo: repo, maps: fm}
	job := func(status JobStatus) *InstantJob {
		return &InstantJob{ID: primitive.NewObjectID(), Status: status, CandidateID: &worker, Location: pt(19.12, 72.84)}
	}

	j := job(JobStatusAccepted)
	s.addWorkerEta(context.Background(), j)
	if j.WorkerEta == nil || j.WorkerEta.EtaMinutes != 11 || j.WorkerEta.RoadDistanceKm != 4.3 {
		t.Fatalf("eta %+v", j.WorkerEta)
	}
	// Asked again within a minute: no new Google call
	j.WorkerEta = nil
	s.addWorkerEta(context.Background(), j)
	if fm.routes != 1 || j.WorkerEta == nil {
		t.Fatalf("routes %d, eta %+v", fm.routes, j.WorkerEta)
	}
	// On site, or an old location ping: no ETA
	onSite := job(JobStatusInProgress)
	s.addWorkerEta(context.Background(), onSite)
	repo.worker.LastPingAt = time.Now().Add(-workerStaleAfter - time.Minute)
	stale := job(JobStatusAccepted)
	s.addWorkerEta(context.Background(), stale)
	if onSite.WorkerEta != nil || stale.WorkerEta != nil {
		t.Fatal("ETA shown when it shouldn't be")
	}
}
