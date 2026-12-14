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

// groupFakeService answers the group routes and /dispatch with a fixed group or error
type groupFakeService struct {
	InstantWorkService
	group *BookingGroup
	err   error
}

func (s groupFakeService) GetGroup(context.Context, primitive.ObjectID, primitive.ObjectID) (*BookingGroup, error) {
	return s.group, s.err
}

func (s groupFakeService) CancelGroup(context.Context, primitive.ObjectID, primitive.ObjectID) (*BookingGroup, error) {
	return s.group, s.err
}

func (s groupFakeService) CreateSpotJob(context.Context, primitive.ObjectID, CreateInstantJobRequest) (*InstantJob, error) {
	return nil, s.err
}

// The group routes answer the group, 404 for one that isn't the hirer's or a bad id, and /dispatch
// says 400 INSTANT_WORKERS_INVALID for a worker count out of range
func TestGroupRoutes(t *testing.T) {
	cases := []struct {
		method, path string
		svc          groupFakeService
		status       int
		code         string
	}{
		{"GET", "/groups/" + primitive.NewObjectID().Hex(), groupFakeService{group: &BookingGroup{WorkersWanted: 3, WorkersFound: 2, Status: GroupPartial}}, 200, ""},
		{"PUT", "/groups/" + primitive.NewObjectID().Hex() + "/cancel", groupFakeService{group: &BookingGroup{WorkersWanted: 2, Status: GroupCancelled}}, 200, ""},
		{"GET", "/groups/" + primitive.NewObjectID().Hex(), groupFakeService{err: ErrGroupNotFound}, 404, "INSTANT_GROUP_NOT_FOUND"},
		{"PUT", "/groups/nope/cancel", groupFakeService{}, 404, "INSTANT_GROUP_NOT_FOUND"},
		{"POST", "/dispatch", groupFakeService{err: ErrWorkersInvalid}, 400, "INSTANT_WORKERS_INVALID"},
	}
	for _, tc := range cases {
		ctrl := &InstantWorkController{service: tc.svc}
		app := fiber.New()
		app.Use(func(c *fiber.Ctx) error { c.Locals("user_id", primitive.NewObjectID().Hex()); return c.Next() })
		app.Get("/groups/:id", ctrl.GetGroup)
		app.Put("/groups/:id/cancel", ctrl.CancelGroup)
		app.Post("/dispatch", ctrl.CreateSpotJob)

		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"workers": 9}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]interface{}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		if resp.StatusCode != tc.status || (tc.code != "" && body["code"] != tc.code) {
			t.Errorf("%s %s: got %d %v", tc.method, tc.path, resp.StatusCode, body)
		}
		if tc.status == 200 && body["workers_wanted"] != float64(tc.svc.group.WorkersWanted) {
			t.Errorf("%s %s: body %v", tc.method, tc.path, body)
		}
	}
}
