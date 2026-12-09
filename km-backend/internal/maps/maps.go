// Package maps is the only place that talks to Google Maps: address search (Places API New),
// address to map pin and back (Geocoding), and road distance and arrival time (Routes).
//
// The server key never leaves the backend. Calls ask Google only for the fields we use (the
// cheaper billing tiers), have short timeouts, and are counted against a daily cap so a bug
// can't run up the bill. When maps are switched off (MAPS_ENABLED) or Google fails, callers
// fall back to straight-line distance.
package maps

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
)

// Travel modes Google understands. Most workers travel by two-wheeler.
const (
	ModeTwoWheeler = "TWO_WHEELER"
	ModeDrive      = "DRIVE"
)

// LatLng is a point on the map
type LatLng struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// Valid is true for a real point that isn't 0,0 (an unset location)
func (p LatLng) Valid() bool {
	return !math.IsNaN(p.Lat) && !math.IsNaN(p.Lng) && p.Lat >= -90 && p.Lat <= 90 && p.Lng >= -180 && p.Lng <= 180 &&
		!(p.Lat == 0 && p.Lng == 0)
}

// key rounds a point to about 100 m, so nearby points share a cache entry
func (p LatLng) key() string { return fmt.Sprintf("%.3f,%.3f", p.Lat, p.Lng) }

// Suggestion is one address search result
type Suggestion struct {
	PlaceID       string `json:"place_id"`
	Text          string `json:"text"`           // the whole line
	MainText      string `json:"main_text"`      // e.g. "Andheri Station (W)"
	SecondaryText string `json:"secondary_text"` // e.g. "Andheri West, Mumbai, Maharashtra, India"
}

// Place is an address with its map pin
type Place struct {
	PlaceID    string  `json:"place_id"`
	Address    string  `json:"address"`
	Lat        float64 `json:"lat"`
	Lng        float64 `json:"lng"`
	Locality   string  `json:"locality,omitempty"`
	PostalCode string  `json:"postal_code,omitempty"`
}

// Point is where the place is
func (p Place) Point() LatLng { return LatLng{Lat: p.Lat, Lng: p.Lng} }

// Route is a road distance and travel time. Polyline is the road line in Google's encoded
// polyline format (overview quality); only single routes have it, not Route Matrix answers.
type Route struct {
	DistanceMeters  int    `json:"distance_meters"`
	DurationSeconds int    `json:"duration_seconds"`
	Polyline        string `json:"polyline,omitempty"`
}

// Minutes is the travel time in whole minutes, rounded up (at least 1)
func (r Route) Minutes() int { return max(1, int(math.Ceil(float64(r.DurationSeconds)/60))) }

// Km is the road distance to the nearest 100 m
func (r Route) Km() float64 { return math.Round(float64(r.DistanceMeters)/100) / 10 }

var (
	ErrDisabled    = apperr.New("MAPS_DISABLED", "Maps aren't available right now.")
	ErrInvalid     = apperr.New("MAPS_INVALID", "Please check the address or location.")
	ErrNotFound    = apperr.New("MAPS_NOT_FOUND", "We couldn't find that place.")
	ErrUnavailable = apperr.New("MAPS_UNAVAILABLE", "Maps aren't responding right now. Please try again.")
	ErrDailyLimit  = apperr.New("MAPS_UNAVAILABLE", "Maps are busy right now. Please try again later.")
)

// Service is what the rest of the backend uses
type Service interface {
	// Enabled says whether Google calls are on (MAPS_ENABLED and a key are set)
	Enabled() bool
	// Autocomplete suggests addresses for typed text. session groups one search's calls into
	// one billed session: the app makes a UUID per search and sends it here and to Place.
	Autocomplete(ctx context.Context, input, session, language string, near *LatLng) ([]Suggestion, error)
	// Place gives the address and pin of a suggestion
	Place(ctx context.Context, placeID, session, language string) (*Place, error)
	// Geocode finds the pin for a typed address
	Geocode(ctx context.Context, address, language string) (*Place, error)
	// Reverse finds the address at a pin
	Reverse(ctx context.Context, at LatLng, language string) (*Place, error)
	// Route is the road distance and time from one point to another
	Route(ctx context.Context, from, to LatLng, mode string) (*Route, error)
	// TravelTimes is the route from each origin to one destination, in the same order; an entry
	// is nil when there's no road route
	TravelTimes(ctx context.Context, origins []LatLng, to LatLng, mode string) ([]*Route, error)
}

// Limits on what callers can send
const (
	minSearchLength = 3
	maxSearchLength = 120
	maxAddress      = 300
	maxOrigins      = 10
)

var (
	sessionPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,36}$`)
	placeIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{10,300}$`)
	languages      = map[string]bool{"en": true, "hi": true, "bn": true, "gu": true, "mr": true}
)

func language(l string) string {
	if l = strings.ToLower(strings.TrimSpace(l)); languages[l] {
		return l
	}
	return "en"
}

func mode(m string) string {
	if strings.ToUpper(strings.TrimSpace(m)) == ModeDrive {
		return ModeDrive
	}
	return ModeTwoWheeler
}

type service struct {
	google *googleClient
	limit  *dailyLimit
	cache  *ttlCache

	mu                sync.Mutex
	matrixDeniedUntil time.Time
	now               func() time.Time
}

// How long answers are kept in memory. Only seconds to minutes, never in the database: Google's
// terms allow brief caching, and this only stops the same screen refresh from paying twice.
const (
	placeTTL  = 30 * time.Minute
	routeTTL  = 2 * time.Minute
	matrixOff = 15 * time.Minute // after Route Matrix is refused, route one by one for a while
)

// NewService gives the maps service. Without MAPS_ENABLED=true and a server key it is switched off.
func NewService(cfg *config.Config) Service {
	if !cfg.MapsEnabled {
		log.Printf("maps: off (MAPS_ENABLED is not \"true\")")
		return &service{now: time.Now}
	}
	if strings.TrimSpace(cfg.GoogleMapsServerKey) == "" {
		log.Printf("maps: MAPS_ENABLED is true but GOOGLE_MAPS_SERVER_KEY is empty; maps stay off")
		return &service{now: time.Now}
	}
	log.Printf("maps: on, up to %d Google calls a day", cfg.MapsDailyLimit)
	return newService(newGoogleClient(cfg.GoogleMapsServerKey, defaultEndpoints), cfg.MapsDailyLimit)
}

func newService(g *googleClient, dailyCap int) *service {
	return &service{google: g, limit: newDailyLimit(dailyCap), cache: newTTLCache(5000), now: time.Now}
}

func (s *service) Enabled() bool { return s != nil && s.google != nil }

// call runs one Google request if maps are on and today's cap isn't used up
func (s *service) call(fn func() error) error {
	if !s.Enabled() {
		return ErrDisabled
	}
	if !s.limit.take(s.now()) {
		return ErrDailyLimit
	}
	return fn()
}

func (s *service) Autocomplete(ctx context.Context, input, session, lang string, near *LatLng) ([]Suggestion, error) {
	input = strings.Join(strings.Fields(input), " ")
	if n := utf8.RuneCountInString(input); n < minSearchLength || n > maxSearchLength {
		return nil, ErrInvalid
	}
	if session != "" && !sessionPattern.MatchString(session) {
		return nil, ErrInvalid
	}
	if near != nil && !near.Valid() {
		near = nil
	}
	var out []Suggestion
	err := s.call(func() (err error) {
		out, err = s.google.autocomplete(ctx, input, session, language(lang), near)
		return err
	})
	return out, err
}

func (s *service) Place(ctx context.Context, placeID, session, lang string) (*Place, error) {
	placeID = strings.TrimSpace(placeID)
	if !placeIDPattern.MatchString(placeID) || (session != "" && !sessionPattern.MatchString(session)) {
		return nil, ErrInvalid
	}
	lang = language(lang)
	key := "place:" + lang + ":" + placeID
	if p, ok := s.cache.get(key, s.now()); ok {
		return p.(*Place), nil
	}
	var p *Place
	err := s.call(func() (err error) {
		p, err = s.google.place(ctx, placeID, session, lang)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.cache.put(key, p, s.now().Add(placeTTL))
	return p, nil
}

func (s *service) Geocode(ctx context.Context, address, lang string) (*Place, error) {
	address = strings.Join(strings.Fields(address), " ")
	if n := utf8.RuneCountInString(address); n < minSearchLength || n > maxAddress {
		return nil, ErrInvalid
	}
	lang = language(lang)
	key := "geo:" + lang + ":" + strings.ToLower(address)
	if p, ok := s.cache.get(key, s.now()); ok {
		return p.(*Place), nil
	}
	var p *Place
	err := s.call(func() (err error) {
		p, err = s.google.geocode(ctx, address, lang)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.cache.put(key, p, s.now().Add(placeTTL))
	return p, nil
}

func (s *service) Reverse(ctx context.Context, at LatLng, lang string) (*Place, error) {
	if !at.Valid() {
		return nil, ErrInvalid
	}
	lang = language(lang)
	key := "rev:" + lang + ":" + at.key()
	if p, ok := s.cache.get(key, s.now()); ok {
		return p.(*Place), nil
	}
	var p *Place
	err := s.call(func() (err error) {
		p, err = s.google.reverse(ctx, at, lang)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.cache.put(key, p, s.now().Add(placeTTL))
	return p, nil
}

func routeKey(from, to LatLng, m string) string {
	return "route:" + m + ":" + from.key() + ">" + to.key()
}

// timeKey holds travel times from Route Matrix, which have no road line. Route never reads
// these, so a route asked for after a radar refresh still gets its line.
func timeKey(from, to LatLng, m string) string {
	return "time:" + m + ":" + from.key() + ">" + to.key()
}

func (s *service) Route(ctx context.Context, from, to LatLng, m string) (*Route, error) {
	if !from.Valid() || !to.Valid() {
		return nil, ErrInvalid
	}
	m = mode(m)
	key := routeKey(from, to, m)
	if r, ok := s.cache.get(key, s.now()); ok {
		return r.(*Route), nil
	}
	var r *Route
	err := s.call(func() (err error) {
		r, err = s.google.route(ctx, from, to, m)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.cache.put(key, r, s.now().Add(routeTTL))
	return r, nil
}

func (s *service) TravelTimes(ctx context.Context, origins []LatLng, to LatLng, m string) ([]*Route, error) {
	if len(origins) == 0 {
		return nil, nil
	}
	if len(origins) > maxOrigins || !to.Valid() {
		return nil, ErrInvalid
	}
	m = mode(m)
	out := make([]*Route, len(origins))

	// Answers already known; ask Google only for the rest
	var ask []int
	for i, o := range origins {
		if !o.Valid() {
			continue
		}
		if r, ok := s.cache.get(routeKey(o, to, m), s.now()); ok {
			out[i] = r.(*Route)
			continue
		}
		if r, ok := s.cache.get(timeKey(o, to, m), s.now()); ok {
			out[i] = r.(*Route)
			continue
		}
		ask = append(ask, i)
	}
	if len(ask) == 0 {
		return out, nil
	}
	if !s.Enabled() {
		return nil, ErrDisabled
	}

	pts := make([]LatLng, len(ask))
	for j, i := range ask {
		pts[j] = origins[i]
	}
	found, err := s.matrix(ctx, pts, to, m)
	if err != nil {
		return nil, err
	}
	for j, i := range ask {
		out[i] = found[j]
		if found[j] != nil {
			s.cache.put(timeKey(origins[i], to, m), found[j], s.now().Add(routeTTL))
		}
	}
	return out, nil
}

// matrix asks Route Matrix for every origin at once. If Google refuses it (the key or project
// isn't allowed it), it routes one origin at a time instead, and keeps doing so for a while
// rather than being refused on every refresh.
func (s *service) matrix(ctx context.Context, origins []LatLng, to LatLng, m string) ([]*Route, error) {
	s.mu.Lock()
	useMatrix := len(origins) > 1 && s.now().After(s.matrixDeniedUntil)
	s.mu.Unlock()

	if useMatrix {
		var found []*Route
		err := s.call(func() (err error) {
			found, err = s.google.matrix(ctx, origins, to, m)
			return err
		})
		if err == nil {
			return found, nil
		}
		var denied *deniedError
		if !errors.As(err, &denied) {
			return nil, err
		}
		log.Printf("maps: Route Matrix refused (%s); routing one by one for %s", denied.reason, matrixOff)
		s.mu.Lock()
		s.matrixDeniedUntil = s.now().Add(matrixOff)
		s.mu.Unlock()
	}

	found := make([]*Route, len(origins))
	errs := make([]error, len(origins))
	var wg sync.WaitGroup
	for i, o := range origins {
		wg.Add(1)
		go func(i int, o LatLng) {
			defer wg.Done()
			errs[i] = s.call(func() (err error) {
				found[i], err = s.google.route(ctx, o, to, m)
				return err
			})
		}(i, o)
	}
	wg.Wait()
	ok := false
	for i, err := range errs {
		if err == nil {
			ok = true
		} else if !errors.Is(err, ErrNotFound) {
			found[i] = nil
		}
	}
	if !ok {
		for _, err := range errs {
			if err != nil && !errors.Is(err, ErrNotFound) {
				return nil, err
			}
		}
	}
	return found, nil
}
