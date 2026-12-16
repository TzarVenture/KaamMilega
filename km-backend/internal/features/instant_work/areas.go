package instant_work

import (
	"context"
	"math"

	"km-backend/internal/common/apperr"
)

// Service areas: the cities where Instant Milega takes bookings (app.instant_service_areas). A
// booking is taken only when its address is inside an active area. With no active areas at all
// there is no limit, so a fresh database or a test still works.

// ServiceArea is one city: a centre and how far from it bookings are taken.
type ServiceArea struct {
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	RadiusKm float64 `json:"radius_km"`
}

// AreaCheck answers "can I book here?" for the app before the hirer fills the booking form.
type AreaCheck struct {
	Areas  []ServiceArea `json:"areas"`
	Served *bool         `json:"served,omitempty"` // only when a point was asked about
	Area   string        `json:"area,omitempty"`   // the area's code when served
}

var ErrAreaNotServed = apperr.New("INSTANT_AREA_NOT_SERVED",
	"Instant Milega isn't in this area yet. We'll tell you when it starts near you")

func (r *InstantWorkRepositoryImpl) ListServiceAreas(ctx context.Context) ([]ServiceArea, error) {
	var rows []ServiceArea
	err := r.conn(ctx).Raw(`SELECT code, name, lat::float8 AS lat, lng::float8 AS lng, radius_km::float8 AS radius_km
		FROM instant_service_areas WHERE active ORDER BY sort_order, name`).Scan(&rows).Error
	if rows == nil {
		rows = []ServiceArea{}
	}
	return rows, err
}

// distanceKm is the straight-line (great-circle) distance between two points
func distanceKm(lat1, lng1, lat2, lng2 float64) float64 {
	const earthKm = 6371.0
	rad := math.Pi / 180
	dLat := (lat2 - lat1) * rad
	dLng := (lng2 - lng1) * rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthKm * math.Asin(math.Min(1, math.Sqrt(a)))
}

// areaFor returns the area that holds the point. Where areas overlap it is the one the point is
// deepest inside (its distance as a share of the radius), so a place in Noida is Noida and not the
// wider Delhi NCR. ok is true when bookings are taken there (also when no areas are set up).
func areaFor(areas []ServiceArea, lat, lng float64) (code string, ok bool) {
	if len(areas) == 0 {
		return "", true
	}
	if a := holdingArea(areas, lat, lng); a != nil {
		return a.Code, true
	}
	return "", false
}

func holdingArea(areas []ServiceArea, lat, lng float64) *ServiceArea {
	var best *ServiceArea
	depth := 1.0
	for i, a := range areas {
		if d := distanceKm(lat, lng, a.Lat, a.Lng) / a.RadiusKm; d <= 1 && (best == nil || d < depth) {
			best, depth = &areas[i], d
		}
	}
	return best
}

// CheckArea lists the active areas and, when a point is given, whether bookings are taken there
func (s *InstantWorkServiceImpl) CheckArea(ctx context.Context, lat, lng *float64) (*AreaCheck, error) {
	areas, err := s.repo.ListServiceAreas(ctx)
	if err != nil {
		return nil, err
	}
	out := &AreaCheck{Areas: areas}
	if lat != nil && lng != nil {
		if !validLocation(*lat, *lng) {
			return nil, ErrInvalidLocation
		}
		code, ok := areaFor(areas, *lat, *lng)
		out.Served, out.Area = &ok, code
	}
	return out, nil
}

// requireServedArea refuses a booking outside every active area
func (s *InstantWorkServiceImpl) requireServedArea(ctx context.Context, lat, lng float64) error {
	areas, err := s.repo.ListServiceAreas(ctx)
	if err != nil {
		return err
	}
	if _, ok := areaFor(areas, lat, lng); !ok {
		return ErrAreaNotServed
	}
	return nil
}
