package maps

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"km-backend/internal/config"

	"github.com/gofiber/fiber/v2"
)

// apiApp mounts the handlers without sign-in (that's AuthMiddleware's job, tested there)
func apiApp(s Service) *fiber.App {
	a := &Api{maps: s, config: &config.Config{}}
	app := fiber.New()
	app.Get("/config", a.status)
	app.Get("/autocomplete", a.autocomplete)
	app.Get("/place/:id", a.place)
	app.Get("/reverse", a.reverse)
	app.Post("/route", a.route)
	return app
}

func call(t *testing.T, app *fiber.App, method, url, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := app.Test(req, 5000)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	var out map[string]any
	json.Unmarshal(b, &out)
	return res.StatusCode, out
}

func TestApiWhenOff(t *testing.T) {
	app := apiApp(NewService(&config.Config{}))
	if code, body := call(t, app, "GET", "/config", ""); code != 200 || body["enabled"] != false {
		t.Fatalf("%d %v", code, body)
	}
	if code, body := call(t, app, "GET", "/autocomplete?q=Andheri", ""); code != 503 || body["code"] != "MAPS_DISABLED" {
		t.Fatalf("%d %v", code, body)
	}
}

func TestApiAnswers(t *testing.T) {
	s, _ := newTest(t, 0)
	app := apiApp(s)

	code, body := call(t, app, "GET", "/autocomplete?q=Andheri+station&session=abcdef12-3456&lat=19.07&lng=72.87", "")
	if code != 200 || len(body["suggestions"].([]any)) == 0 {
		t.Fatalf("autocomplete %d %v", code, body)
	}
	if code, body = call(t, app, "GET", "/place/ChIJD3Zj-9PJ5zsRPXoYeDzhiNw", ""); code != 200 || body["lat"] != 19.120523 {
		t.Fatalf("place %d %v", code, body)
	}
	if code, _ = call(t, app, "GET", "/place/ChIJinvalid000", ""); code != 404 {
		t.Fatalf("bad place %d", code)
	}
	if code, _ = call(t, app, "GET", "/reverse?lat=abc&lng=72", ""); code != 400 {
		t.Fatalf("bad reverse %d", code)
	}
	code, body = call(t, app, "POST", "/route", `{"from":{"lat":19.076,"lng":72.8777},"to":{"lat":19.2183,"lng":72.9781}}`)
	if code != 200 || body["eta_minutes"] != 37.0 || body["distance_km"] != 22.7 || body["mode"] != ModeTwoWheeler ||
		body["polyline"] != "_p~iF~ps|U_ulLnnqC_mqNvxq`@" {
		t.Fatalf("route %d %v", code, body)
	}
	if code, _ = call(t, app, "POST", "/route", `{"from":{"lat":0,"lng":0},"to":{"lat":19.2,"lng":72.9}}`); code != 400 {
		t.Fatalf("bad route %d", code)
	}
}
