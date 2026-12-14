package instant_work

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// safetyErrService answers every SOS and report with one error
type safetyErrService struct {
	InstantWorkService
	err error
}

func (s safetyErrService) SendSOS(context.Context, primitive.ObjectID, primitive.ObjectID, SOSRequest) (*SOSResponse, error) {
	return nil, s.err
}

func (s safetyErrService) ReportProblem(context.Context, primitive.ObjectID, primitive.ObjectID, ReportRequest) (*BookingReport, error) {
	return nil, s.err
}

// The app gets 429 for an SOS sent too soon (with when to retry), 409 for the state conflicts and
// 404 for a booking that isn't theirs, each with its code
func TestSafetyErrorStatuses(t *testing.T) {
	cases := []struct {
		path   string
		err    error
		status int
		code   string
	}{
		{"sos", ErrSOSTooSoon, 429, "SOS_TOO_SOON"},
		{"sos", ErrSOSNotLive, 409, "SOS_BOOKING_NOT_LIVE"},
		{"sos", ErrSOSBadInput, 400, "SOS_INVALID"},
		{"sos", ErrJobNotFound, 404, "INSTANT_JOB_NOT_FOUND"},
		{"report", ErrReportAlreadyOpen, 409, "REPORT_ALREADY_OPEN"},
		{"report", ErrReportTooLate, 409, "REPORT_WINDOW_CLOSED"},
		{"report", ErrReportInvalid, 400, "REPORT_INVALID"},
	}
	for _, tc := range cases {
		ctrl := &InstantWorkController{service: safetyErrService{err: tc.err}}
		app := fiber.New()
		app.Use(func(c *fiber.Ctx) error { c.Locals("user_id", primitive.NewObjectID().Hex()); return c.Next() })
		app.Post("/jobs/:id/sos", ctrl.SendSOS)
		app.Post("/jobs/:id/report", ctrl.ReportProblem)

		req := httptest.NewRequest("POST", "/jobs/"+primitive.NewObjectID().Hex()+"/"+tc.path, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]interface{}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		if resp.StatusCode != tc.status || body["code"] != tc.code {
			t.Errorf("%s %v: got %d %v", tc.path, tc.err, resp.StatusCode, body)
		}
		if tc.err == ErrSOSTooSoon && body["retry_after_seconds"] != float64(120) {
			t.Errorf("retry_after_seconds %v", body["retry_after_seconds"])
		}
	}
}
