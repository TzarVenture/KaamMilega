package maps

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// endpoints are Google's addresses (tests point them at a local server)
type endpoints struct {
	routes  string // https://routes.googleapis.com
	places  string // https://places.googleapis.com
	geocode string // https://geocode.googleapis.com
}

var defaultEndpoints = endpoints{
	routes:  "https://routes.googleapis.com",
	places:  "https://places.googleapis.com",
	geocode: "https://geocode.googleapis.com",
}

// Only the fields we use: Google bills by the fields asked for
const (
	maskAutocomplete = "suggestions.placePrediction.placeId,suggestions.placePrediction.text.text,suggestions.placePrediction.structuredFormat"
	maskPlace        = "id,formattedAddress,location"
	maskGeocode      = "results.placeId,results.location,results.formattedAddress,results.postalAddress.locality,results.postalAddress.postalCode"
	maskRoute        = "routes.duration,routes.distanceMeters,routes.polyline.encodedPolyline"
	maskMatrix       = "originIndex,destinationIndex,duration,distanceMeters,condition"
)

// googleClient makes the HTTP calls. The key goes in a header, never in a URL, so it can't end
// up in a log line.
type googleClient struct {
	key  string
	at   endpoints
	http *http.Client
}

func newGoogleClient(key string, at endpoints) *googleClient {
	return &googleClient{key: key, at: at, http: &http.Client{Timeout: 5 * time.Second}}
}

// deniedError is Google refusing the key for a service (not enabled, not allowed on the key)
type deniedError struct{ reason string }

func (e *deniedError) Error() string { return "maps: google refused the request: " + e.reason }

// googleError is Google's error body. Route Matrix wraps it in a list.
type googleError struct {
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
		Details []struct {
			Reason string `json:"reason"`
		} `json:"details"`
	} `json:"error"`
}

func (c *googleClient) do(ctx context.Context, method, u, mask string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return err
	}
	req.Header.Set("X-Goog-Api-Key", c.key)
	if mask != "" {
		req.Header.Set("X-Goog-FieldMask", mask)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		log.Printf("maps: %s %s: %v", method, req.URL.Path, err)
		return ErrUnavailable
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return ErrUnavailable
	}
	if res.StatusCode >= 300 {
		return c.failure(req.URL.Path, res.StatusCode, data)
	}
	if err := json.Unmarshal(data, out); err != nil {
		log.Printf("maps: %s: unreadable answer: %v", req.URL.Path, err)
		return ErrUnavailable
	}
	return nil
}

// failure turns Google's error into ours
func (c *googleClient) failure(path string, status int, data []byte) error {
	var ge googleError
	if json.Unmarshal(data, &ge) != nil {
		var list []googleError
		if json.Unmarshal(data, &list) == nil && len(list) > 0 {
			ge = list[0]
		}
	}
	reason := ge.Error.Status
	for _, d := range ge.Error.Details {
		if d.Reason != "" {
			reason += " " + d.Reason
		}
	}
	switch {
	case status == http.StatusNotFound,
		status == http.StatusBadRequest && strings.Contains(strings.ToLower(ge.Error.Message), "not valid"):
		return ErrNotFound
	case status == http.StatusBadRequest:
		log.Printf("maps: %s: %d %s: %s", path, status, reason, ge.Error.Message)
		return ErrInvalid
	case status == http.StatusForbidden || status == http.StatusUnauthorized:
		log.Printf("maps: %s: refused (%d %s): %s", path, status, reason, ge.Error.Message)
		return &deniedError{reason: strings.TrimSpace(reason)}
	default:
		log.Printf("maps: %s: %d %s: %s", path, status, reason, ge.Error.Message)
		return ErrUnavailable
	}
}

// --- Places (New) ---

type latLngJSON struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func (c *googleClient) autocomplete(ctx context.Context, input, session, lang string, near *LatLng) ([]Suggestion, error) {
	body := map[string]any{
		"input":               input,
		"includedRegionCodes": []string{"in"},
		"languageCode":        lang,
	}
	if session != "" {
		body["sessionToken"] = session
	}
	if near != nil {
		body["locationBias"] = map[string]any{"circle": map[string]any{
			"center": latLngJSON{near.Lat, near.Lng},
			"radius": 30000.0,
		}}
	}
	var res struct {
		Suggestions []struct {
			PlacePrediction *struct {
				PlaceID string `json:"placeId"`
				Text    struct {
					Text string `json:"text"`
				} `json:"text"`
				StructuredFormat struct {
					MainText struct {
						Text string `json:"text"`
					} `json:"mainText"`
					SecondaryText struct {
						Text string `json:"text"`
					} `json:"secondaryText"`
				} `json:"structuredFormat"`
			} `json:"placePrediction"`
		} `json:"suggestions"`
	}
	if err := c.do(ctx, http.MethodPost, c.at.places+"/v1/places:autocomplete", maskAutocomplete, body, &res); err != nil {
		return nil, err
	}
	out := make([]Suggestion, 0, len(res.Suggestions))
	for _, s := range res.Suggestions {
		p := s.PlacePrediction
		if p == nil || p.PlaceID == "" {
			continue
		}
		out = append(out, Suggestion{
			PlaceID:       p.PlaceID,
			Text:          p.Text.Text,
			MainText:      p.StructuredFormat.MainText.Text,
			SecondaryText: p.StructuredFormat.SecondaryText.Text,
		})
	}
	return out, nil
}

func (c *googleClient) place(ctx context.Context, placeID, session, lang string) (*Place, error) {
	q := url.Values{"languageCode": {lang}, "regionCode": {"IN"}}
	if session != "" {
		q.Set("sessionToken", session)
	}
	var res struct {
		ID               string     `json:"id"`
		FormattedAddress string     `json:"formattedAddress"`
		Location         latLngJSON `json:"location"`
	}
	u := c.at.places + "/v1/places/" + url.PathEscape(placeID) + "?" + q.Encode()
	if err := c.do(ctx, http.MethodGet, u, maskPlace, nil, &res); err != nil {
		return nil, err
	}
	p := &Place{PlaceID: res.ID, Address: res.FormattedAddress, Lat: res.Location.Latitude, Lng: res.Location.Longitude}
	if !p.Point().Valid() {
		return nil, ErrNotFound
	}
	return p, nil
}

// --- Geocoding (v4) ---

type geocodeResult struct {
	Results []struct {
		PlaceID          string     `json:"placeId"`
		Location         latLngJSON `json:"location"`
		FormattedAddress string     `json:"formattedAddress"`
		PostalAddress    struct {
			Locality   string `json:"locality"`
			PostalCode string `json:"postalCode"`
		} `json:"postalAddress"`
	} `json:"results"`
}

func (g geocodeResult) first() (*Place, error) {
	for _, r := range g.Results {
		p := &Place{PlaceID: r.PlaceID, Address: r.FormattedAddress, Lat: r.Location.Latitude, Lng: r.Location.Longitude,
			Locality: r.PostalAddress.Locality, PostalCode: r.PostalAddress.PostalCode}
		if p.Point().Valid() && p.Address != "" {
			return p, nil
		}
	}
	return nil, ErrNotFound
}

func (c *googleClient) geocode(ctx context.Context, address, lang string) (*Place, error) {
	q := url.Values{"regionCode": {"IN"}, "languageCode": {lang}}
	var res geocodeResult
	u := c.at.geocode + "/v4beta/geocode/address/" + url.PathEscape(address) + "?" + q.Encode()
	if err := c.do(ctx, http.MethodGet, u, maskGeocode, nil, &res); err != nil {
		return nil, err
	}
	return res.first()
}

func (c *googleClient) reverse(ctx context.Context, at LatLng, lang string) (*Place, error) {
	q := url.Values{"languageCode": {lang}}
	var res geocodeResult
	u := fmt.Sprintf("%s/v4beta/geocode/location/%s,%s?%s", c.at.geocode, strconv.FormatFloat(at.Lat, 'f', 6, 64),
		strconv.FormatFloat(at.Lng, 'f', 6, 64), q.Encode())
	if err := c.do(ctx, http.MethodGet, u, maskGeocode, nil, &res); err != nil {
		return nil, err
	}
	return res.first()
}

// --- Routes ---

func waypoint(p LatLng) map[string]any {
	return map[string]any{"location": map[string]any{"latLng": latLngJSON{p.Lat, p.Lng}}}
}

// seconds reads Google's "2172s"
func seconds(d string) (int, bool) {
	f, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(d), "s"), 64)
	if err != nil || f < 0 {
		return 0, false
	}
	return int(f + 0.5), true
}

// Traffic isn't asked for: traffic-aware routing is a pricier tier, and for a worker a few
// kilometres away the plain estimate is close enough.
func (c *googleClient) route(ctx context.Context, from, to LatLng, m string) (*Route, error) {
	body := map[string]any{"origin": waypoint(from), "destination": waypoint(to), "travelMode": m}
	var res struct {
		Routes []struct {
			DistanceMeters int    `json:"distanceMeters"`
			Duration       string `json:"duration"`
			Polyline       struct {
				EncodedPolyline string `json:"encodedPolyline"`
			} `json:"polyline"`
		} `json:"routes"`
	}
	if err := c.do(ctx, http.MethodPost, c.at.routes+"/directions/v2:computeRoutes", maskRoute, body, &res); err != nil {
		return nil, err
	}
	if len(res.Routes) == 0 {
		return nil, ErrNotFound
	}
	secs, ok := seconds(res.Routes[0].Duration)
	if !ok {
		return nil, ErrUnavailable
	}
	return &Route{DistanceMeters: res.Routes[0].DistanceMeters, DurationSeconds: secs,
		Polyline: res.Routes[0].Polyline.EncodedPolyline}, nil
}

func (c *googleClient) matrix(ctx context.Context, origins []LatLng, to LatLng, m string) ([]*Route, error) {
	o := make([]map[string]any, len(origins))
	for i, p := range origins {
		o[i] = map[string]any{"waypoint": waypoint(p)}
	}
	body := map[string]any{
		"origins":      o,
		"destinations": []map[string]any{{"waypoint": waypoint(to)}},
		"travelMode":   m,
	}
	// One element per origin. Index 0 is left out of the JSON, which reads as 0.
	var res []struct {
		OriginIndex    int    `json:"originIndex"`
		DistanceMeters int    `json:"distanceMeters"`
		Duration       string `json:"duration"`
		Condition      string `json:"condition"`
	}
	if err := c.do(ctx, http.MethodPost, c.at.routes+"/distanceMatrix/v2:computeRouteMatrix", maskMatrix, body, &res); err != nil {
		return nil, err
	}
	out := make([]*Route, len(origins))
	for _, e := range res {
		if e.OriginIndex < 0 || e.OriginIndex >= len(out) || e.Condition != "ROUTE_EXISTS" {
			continue
		}
		if secs, ok := seconds(e.Duration); ok {
			out[e.OriginIndex] = &Route{DistanceMeters: e.DistanceMeters, DurationSeconds: secs}
		}
	}
	return out, nil
}
