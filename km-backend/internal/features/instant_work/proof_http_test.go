package instant_work

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// proofFakeService records what the photo and arrival routes pass on
type proofFakeService struct {
	InstantWorkService
	err     error
	gps     *ArrivalGPS
	upload  *PhotoUpload
	content []byte
}

func (s *proofFakeService) MarkArrived(_ context.Context, _, _ primitive.ObjectID, gps *ArrivalGPS) (*InstantJob, error) {
	s.gps = gps
	return &InstantJob{}, s.err
}

func (s *proofFakeService) AddJobPhoto(_ context.Context, _, _ primitive.ObjectID, in PhotoUpload) (*JobPhoto, error) {
	s.upload = &in
	s.content, _ = io.ReadAll(in.File)
	return &JobPhoto{}, s.err
}

func proofApp(svc *proofFakeService) *fiber.App {
	ctrl := &InstantWorkController{service: svc}
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error { c.Locals("user_id", primitive.NewObjectID().Hex()); return c.Next() })
	app.Put("/jobs/:id/arrived", ctrl.MarkArrived)
	app.Post("/jobs/:id/photos", ctrl.AddJobPhoto)
	return app
}

func decode(t *testing.T, body io.Reader) map[string]interface{} {
	t.Helper()
	var out map[string]interface{}
	_ = json.NewDecoder(body).Decode(&out)
	return out
}

// The arrival route passes the GPS on, takes no body from old apps, and answers 422 with the
// distance when the worker is too far
func TestArrivedRouteGPS(t *testing.T) {
	path := "/jobs/" + primitive.NewObjectID().Hex() + "/arrived"

	svc := &proofFakeService{}
	req := httptest.NewRequest("PUT", path, strings.NewReader(`{"lat": 19.07, "lng": 72.87, "accuracy": 8}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := proofApp(svc).Test(req)
	if err != nil || resp.StatusCode != 200 || svc.gps == nil || *svc.gps.Lat != 19.07 || *svc.gps.AccuracyM != 8 {
		t.Fatalf("with GPS: %v %d %+v", err, resp.StatusCode, svc.gps)
	}

	svc = &proofFakeService{}
	resp, _ = proofApp(svc).Test(httptest.NewRequest("PUT", path, nil))
	if resp.StatusCode != 200 || svc.gps == nil || svc.gps.Lat != nil {
		t.Fatalf("old app: %d %+v", resp.StatusCode, svc.gps)
	}

	// An old app's empty JSON with no content type still arrives, without GPS
	svc = &proofFakeService{}
	resp, _ = proofApp(svc).Test(httptest.NewRequest("PUT", path, strings.NewReader(`{}`)))
	if resp.StatusCode != 200 || svc.gps == nil || svc.gps.Lat != nil {
		t.Fatalf("old app with {}: %d %+v", resp.StatusCode, svc.gps)
	}

	// A new app sending numbers as text gets told, instead of a silent unverified arrival
	svc = &proofFakeService{}
	req = httptest.NewRequest("PUT", path, strings.NewReader(`{"lat": "19.07", "lng": "72.87"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = proofApp(svc).Test(req)
	if body := decode(t, resp.Body); resp.StatusCode != 400 || body["code"] != "INSTANT_LOCATION_INVALID" || svc.gps != nil {
		t.Fatalf("lat as text: %d %v", resp.StatusCode, body)
	}

	svc = &proofFakeService{err: &TooFarError{DistanceM: 849.6}}
	req = httptest.NewRequest("PUT", path, strings.NewReader(`{"lat": 19.078, "lng": 72.87}`))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = proofApp(svc).Test(req)
	body := decode(t, resp.Body)
	if resp.StatusCode != 422 || body["code"] != "INSTANT_TOO_FAR" || body["distance_m"] != 850.0 || !strings.Contains(body["error"].(string), "You're 850 m away") {
		t.Fatalf("too far: %d %v", resp.StatusCode, body)
	}
}

func multipartPhoto(t *testing.T, fields map[string]string, file []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	if file != nil {
		fw, _ := w.CreateFormFile("photo", "IMG_1.jpg")
		_, _ = fw.Write(file)
	}
	_ = w.Close()
	return &buf, w.FormDataContentType()
}

// The photo route reads the form into an upload, and maps the photo errors to their statuses
func TestPhotoUploadRoute(t *testing.T) {
	path := "/jobs/" + primitive.NewObjectID().Hex() + "/photos"
	fields := map[string]string{"lat": "19.07", "lng": "72.87", "taken_at": "2026-12-14T10:30:00+05:30"}

	svc := &proofFakeService{}
	body, ct := multipartPhoto(t, fields, jpegBytes)
	req := httptest.NewRequest("POST", path, body)
	req.Header.Set("Content-Type", ct)
	resp, err := proofApp(svc).Test(req)
	if err != nil || resp.StatusCode != 201 {
		t.Fatalf("upload: %v %d", err, resp.StatusCode)
	}
	if u := svc.upload; *u.Lat != 19.07 || *u.Lng != 72.87 || u.TakenAt == nil || u.TakenAt.UTC().Hour() != 5 || !bytes.Equal(svc.content, jpegBytes) {
		t.Fatalf("upload passed on: %+v", u)
	}

	cases := []struct {
		fields map[string]string
		file   []byte
		err    error
		status int
		code   string
	}{
		{fields, nil, nil, 415, "INSTANT_PHOTO_TYPE"},
		{map[string]string{"lat": "north"}, jpegBytes, nil, 400, "INSTANT_LOCATION_INVALID"},
		{map[string]string{"taken_at": "yesterday"}, jpegBytes, nil, 400, "INSTANT_PHOTO_TIME_INVALID"},
		{fields, jpegBytes, ErrPhotoLimit, 409, "INSTANT_PHOTO_LIMIT"},
		{fields, jpegBytes, ErrPhotoWindowClosed, 409, "INSTANT_PHOTO_WINDOW_CLOSED"},
		{fields, jpegBytes, ErrPhotoTooBig, 413, "INSTANT_PHOTO_TOO_BIG"},
		{fields, jpegBytes, &TooFarError{DistanceM: 300}, 422, "INSTANT_TOO_FAR"},
		{fields, jpegBytes, ErrJobNotFound, 404, "INSTANT_JOB_NOT_FOUND"},
	}
	for _, tc := range cases {
		body, ct := multipartPhoto(t, tc.fields, tc.file)
		req := httptest.NewRequest("POST", path, body)
		req.Header.Set("Content-Type", ct)
		resp, err := proofApp(&proofFakeService{err: tc.err}).Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if got := decode(t, resp.Body); resp.StatusCode != tc.status || got["code"] != tc.code {
			t.Errorf("%v: %d %v, want %d %s", tc.err, resp.StatusCode, got, tc.status, tc.code)
		}
	}
}
