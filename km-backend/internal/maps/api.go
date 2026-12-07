package maps

import (
	"errors"
	"strconv"
	"strings"

	common_api "km-backend/internal/common/api"
	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
)

// Api is /api/maps: address search, map pins and routes for the website and the app.
// Signed-in members only, and rate-limited per member (see middleware/ratelimit.go).
type Api struct {
	maps   Service
	config *config.Config
}

func NewApi(maps Service, cfg *config.Config) common_api.Route {
	return &Api{maps: maps, config: cfg}
}

func (a *Api) Setup(app *fiber.App) {
	g := app.Group("/api/maps", middleware.AuthMiddleware(a.config.JWTSecret))
	g.Get("/config", a.status)
	g.Get("/autocomplete", a.autocomplete)
	g.Get("/place/:id", a.place)
	g.Get("/geocode", a.geocode)
	g.Get("/reverse", a.reverse)
	g.Post("/route", a.route)
}

// Language is the answer language for a request: ?lang=, else the first language in
// Accept-Language, else English. Use the same one for a search and its place lookup, so the
// lookup is answered from the cache.
func Language(query, acceptLanguage string) string {
	if query != "" {
		return language(query)
	}
	if i := strings.IndexAny(acceptLanguage, ",;-"); i >= 0 {
		acceptLanguage = acceptLanguage[:i]
	}
	return language(acceptLanguage)
}

func lang(c *fiber.Ctx) string { return Language(c.Query("lang"), c.Get(fiber.HeaderAcceptLanguage)) }

func fail(c *fiber.Ctx, err error) error {
	status := fiber.StatusInternalServerError
	switch {
	case errors.Is(err, ErrInvalid):
		status = fiber.StatusBadRequest
	case errors.Is(err, ErrNotFound):
		status = fiber.StatusNotFound
	case errors.Is(err, ErrDisabled), errors.Is(err, ErrUnavailable), errors.Is(err, ErrDailyLimit):
		status = fiber.StatusServiceUnavailable
	default:
		// a refused key or anything unexpected: the reason is logged, the member sees "try again"
		err = ErrUnavailable
		status = fiber.StatusServiceUnavailable
	}
	return c.Status(status).JSON(apperr.Body(err))
}

// point reads lat and lng from the query; ok is false when either is missing or bad
func point(c *fiber.Ctx, latKey, lngKey string) (LatLng, bool, error) {
	ls, gs := c.Query(latKey), c.Query(lngKey)
	if ls == "" && gs == "" {
		return LatLng{}, false, nil
	}
	lat, err1 := strconv.ParseFloat(ls, 64)
	lng, err2 := strconv.ParseFloat(gs, 64)
	p := LatLng{Lat: lat, Lng: lng}
	if err1 != nil || err2 != nil || !p.Valid() {
		return LatLng{}, false, ErrInvalid
	}
	return p, true, nil
}

// GET /api/maps/config: whether address search and routes are on
func (a *Api) status(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"enabled": a.maps.Enabled()})
}

// GET /api/maps/autocomplete?q=&session=&lat=&lng=&lang=
func (a *Api) autocomplete(c *fiber.Ctx) error {
	near, ok, err := point(c, "lat", "lng")
	if err != nil {
		return fail(c, err)
	}
	var bias *LatLng
	if ok {
		bias = &near
	}
	list, err := a.maps.Autocomplete(c.UserContext(), c.Query("q"), c.Query("session"), lang(c), bias)
	if err != nil {
		return fail(c, err)
	}
	if list == nil {
		list = []Suggestion{}
	}
	return c.JSON(fiber.Map{"suggestions": list})
}

// GET /api/maps/place/:id?session=&lang=
func (a *Api) place(c *fiber.Ctx) error {
	p, err := a.maps.Place(c.UserContext(), c.Params("id"), c.Query("session"), lang(c))
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(p)
}

// GET /api/maps/geocode?address=&lang=
func (a *Api) geocode(c *fiber.Ctx) error {
	p, err := a.maps.Geocode(c.UserContext(), c.Query("address"), lang(c))
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(p)
}

// GET /api/maps/reverse?lat=&lng=&lang=
func (a *Api) reverse(c *fiber.Ctx) error {
	at, ok, err := point(c, "lat", "lng")
	if err == nil && !ok {
		err = ErrInvalid
	}
	if err != nil {
		return fail(c, err)
	}
	p, err := a.maps.Reverse(c.UserContext(), at, lang(c))
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(p)
}

type routeRequest struct {
	From LatLng `json:"from"`
	To   LatLng `json:"to"`
	Mode string `json:"mode"` // TWO_WHEELER (default) or DRIVE
}

// RouteResult is a route as the apps show it
type RouteResult struct {
	DistanceMeters  int     `json:"distance_meters"`
	DurationSeconds int     `json:"duration_seconds"`
	DistanceKm      float64 `json:"distance_km"`
	EtaMinutes      int     `json:"eta_minutes"`
	Mode            string  `json:"mode"`
	// Polyline is the road line, Google encoded polyline format (decode it in the app to draw)
	Polyline string `json:"polyline,omitempty"`
}

// POST /api/maps/route {from:{lat,lng}, to:{lat,lng}, mode}
func (a *Api) route(c *fiber.Ctx) error {
	var req routeRequest
	if err := c.BodyParser(&req); err != nil {
		return fail(c, ErrInvalid)
	}
	m := mode(req.Mode)
	r, err := a.maps.Route(c.UserContext(), req.From, req.To, m)
	if err != nil {
		return fail(c, err)
	}
	return c.JSON(RouteResult{DistanceMeters: r.DistanceMeters, DurationSeconds: r.DurationSeconds,
		DistanceKm: r.Km(), EtaMinutes: r.Minutes(), Mode: m, Polyline: r.Polyline})
}
