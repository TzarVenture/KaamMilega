package instant_work

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"km-backend/internal/maps"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Road distance and arrival times from Google Maps. All of this is extra: when maps are off or
// Google is slow, the radar and the active job still work on straight-line distance.
const (
	radarEtaWorkers = 5                       // only the closest few get a drive time (each costs)
	mapsWait        = 2500 * time.Millisecond // a radar refresh never waits longer for Google
	jobEtaTTL       = time.Minute             // a travelling worker's ETA is worked out at most once a minute
)

// TravelInfo is how far the worker is by road and when they should arrive. Polyline is the road
// line from where the worker was at UpdatedAt to the home, in Google's encoded polyline format;
// the app decodes it to draw the route and trims the part already ridden.
type TravelInfo struct {
	EtaMinutes     int       `json:"eta_minutes"`
	RoadDistanceKm float64   `json:"road_distance_km"`
	Mode           string    `json:"mode"`
	Polyline       string    `json:"polyline,omitempty"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// WorkerLocation is where the worker's phone last said it was, shown to the hirer while the
// worker is on the way (like a ride app). UpdatedAt is the time of that ping.
type WorkerLocation struct {
	Lat       float64   `json:"lat"`
	Lng       float64   `json:"lng"`
	UpdatedAt time.Time `json:"updated_at"`
}

// jobEtas remembers each travelling job's last ETA for a minute
type jobEtas struct {
	mu   sync.Mutex
	byID map[primitive.ObjectID]*TravelInfo
}

func (e *jobEtas) get(id primitive.ObjectID, now time.Time) (*TravelInfo, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	t, ok := e.byID[id]
	if !ok || now.Sub(t.UpdatedAt) >= jobEtaTTL {
		return nil, false
	}
	return t, true
}

func (e *jobEtas) put(id primitive.ObjectID, t *TravelInfo) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.byID == nil || len(e.byID) > 5000 {
		e.byID = make(map[primitive.ObjectID]*TravelInfo)
	}
	e.byID[id] = t
}

func pointOf(g GeoJSONPoint) (maps.LatLng, bool) {
	if len(g.Coordinates) != 2 {
		return maps.LatLng{}, false
	}
	p := maps.LatLng{Lat: g.Coordinates[1], Lng: g.Coordinates[0]}
	return p, p.Valid()
}

// addRadarEtas gives the closest workers a drive time to the hirer's point. It must run on the
// true locations, before they are moved for privacy, and only rounded values are shown.
func (s *InstantWorkServiceImpl) addRadarEtas(ctx context.Context, to maps.LatLng, candidates []NearbyCandidateResult) {
	if s.maps == nil || !s.maps.Enabled() || len(candidates) == 0 {
		return
	}
	idx := make([]int, 0, len(candidates))
	for i := range candidates {
		if _, ok := pointOf(candidates[i].Location); ok {
			idx = append(idx, i)
		}
	}
	sort.SliceStable(idx, func(a, b int) bool {
		return candidates[idx[a]].DistanceMeters < candidates[idx[b]].DistanceMeters
	})
	if len(idx) > radarEtaWorkers {
		idx = idx[:radarEtaWorkers]
	}
	if len(idx) == 0 {
		return
	}
	origins := make([]maps.LatLng, len(idx))
	for j, i := range idx {
		origins[j], _ = pointOf(candidates[i].Location)
	}
	ctx, cancel := context.WithTimeout(ctx, mapsWait)
	defer cancel()
	routes, err := s.maps.TravelTimes(ctx, origins, to, maps.ModeTwoWheeler)
	if err != nil {
		return // straight-line distance only
	}
	for j, i := range idx {
		if r := routes[j]; r != nil {
			eta, km := r.Minutes(), r.Km()
			candidates[i].EtaMinutes = &eta
			candidates[i].RoadDistanceKm = &km
		}
	}
}

// addWorkerTravel fills in a job the worker has accepted and is travelling to:
//   - worker_eta: the drive time, road distance and road line from the worker's last location
//     ping (maps on; worked out at most once a minute per job)
//   - worker_location: for the hirer only (withLocation), where that ping was, so their map can
//     show the worker coming
//
// Nothing is added once the worker has started, or when their last ping is old (phone offline
// or location off), so the hirer never sees a stale position as if it were live.
func (s *InstantWorkServiceImpl) addWorkerTravel(ctx context.Context, job *InstantJob, withLocation bool) {
	if job == nil || job.Status != JobStatusAccepted || job.CandidateID == nil {
		return
	}
	mapsOn := s.maps != nil && s.maps.Enabled()
	now := time.Now()
	var cached *TravelInfo
	haveEta := false
	if mapsOn {
		cached, haveEta = s.etas.get(job.ID, now)
	}
	if haveEta && !withLocation {
		job.WorkerEta = cached
		return
	}
	if !mapsOn && !withLocation {
		return
	}

	w, err := s.repo.GetWorkerByUserID(ctx, *job.CandidateID)
	if err != nil || w == nil || now.Sub(w.LastPingAt) > workerStaleAfter {
		return
	}
	from, ok := pointOf(w.Location)
	if !ok {
		return
	}
	if withLocation {
		job.WorkerLocation = &WorkerLocation{Lat: from.Lat, Lng: from.Lng, UpdatedAt: w.LastPingAt}
	}
	if haveEta {
		job.WorkerEta = cached
		return
	}
	to, ok := pointOf(job.Location)
	if !mapsOn || !ok {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, mapsWait)
	defer cancel()
	r, err := s.maps.Route(ctx, from, to, maps.ModeTwoWheeler)
	if err != nil {
		return
	}
	t := &TravelInfo{EtaMinutes: r.Minutes(), RoadDistanceKm: r.Km(), Mode: maps.ModeTwoWheeler,
		Polyline: r.Polyline, UpdatedAt: now}
	s.etas.put(job.ID, t)
	job.WorkerEta = t
}

var ErrPlaceNotFound = invalid("we couldn't find that address. Please choose it again")

// placeForJob takes the job's pin and address from the place the hirer picked in the address
// search, so the coordinates come from Google and not from the app. Without a place id, or with
// maps off, the typed address and coordinates are used as before. If Google is down, the app's
// coordinates are used when it sent them.
func (s *InstantWorkServiceImpl) placeForJob(ctx context.Context, req CreateInstantJobRequest) (CreateInstantJobRequest, error) {
	if req.PlaceID == "" || s.maps == nil || !s.maps.Enabled() {
		return req, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	p, err := s.maps.Place(ctx, req.PlaceID, req.SessionToken, req.Language)
	switch {
	case errors.Is(err, maps.ErrNotFound), errors.Is(err, maps.ErrInvalid):
		return req, ErrPlaceNotFound
	case err != nil:
		if validLocation(req.Lat, req.Lng) {
			return req, nil
		}
		return req, err
	}
	req.Lat, req.Lng = p.Lat, p.Lng
	if len([]rune(req.Address)) < 3 {
		req.Address = p.Address
	}
	return req, nil
}
