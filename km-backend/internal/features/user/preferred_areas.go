package user

import (
	"context"
	"time"

	"km-backend/internal/common/api"
	"km-backend/internal/common/apperr"
	"km-backend/internal/config"
	"km-backend/internal/database"
	"km-backend/internal/features/city"
	"km-backend/internal/middleware"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Preferred areas: the industrial areas and sectors where a job seeker wants to work, next to the
// city on their profile. Job alerts and suggested candidates put matches in these areas first.

// MaxPreferredAreas is how many areas one person can pick
const MaxPreferredAreas = 20

var (
	ErrPreferredAreaInvalid  = apperr.New("PREFERRED_AREA_INVALID", "Please choose areas from the list.")
	ErrPreferredAreasTooMany = apperr.New("PREFERRED_AREAS_TOO_MANY", "You can choose up to 20 areas.")
)

type PreferredArea struct {
	AreaID   primitive.ObjectID `bson:"area_id" json:"area_id"`
	Name     string             `bson:"name" json:"name"`
	CityID   primitive.ObjectID `bson:"city_id" json:"city_id"`
	CityName string             `bson:"city_name" json:"city_name"`
}

type PreferredAreasApi struct {
	users  *mongo.Collection
	cities *mongo.Collection
	areas  *city.AreaRepository
	cfg    *config.Config
}

func NewPreferredAreasApi(db *database.MongodbDB, areas *city.AreaRepository, cfg *config.Config) api.Route {
	return &PreferredAreasApi{users: db.DB.Collection("users"), cities: db.DB.Collection("cities"), areas: areas, cfg: cfg}
}

func (a *PreferredAreasApi) Setup(app *fiber.App) {
	app.Put("/api/user/preferred-areas", middleware.AuthMiddleware(a.cfg.JWTSecret), a.save)
}

// PUT /api/user/preferred-areas {"area_ids": [...]} replaces the whole list; an empty list clears it
func (a *PreferredAreasApi) save(c *fiber.Ctx) error {
	var req struct {
		AreaIDs []string `json:"area_ids"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	ctx, cancel := context.WithTimeout(c.Context(), 15*time.Second)
	defer cancel()
	me := savedOwner(c)
	picked, err := a.pick(ctx, me, req.AreaIDs)
	if err != nil {
		return apperr.Respond(c, err)
	}
	// Only this field is written, so a profile edit at the same moment is not undone
	if _, err := a.users.UpdateOne(ctx, bson.M{"_id": me}, bson.M{"$set": bson.M{"preferred_areas": picked, "updated_at": time.Now()}}); err != nil {
		return apperr.Respond(c, err)
	}
	return c.JSON(fiber.Map{"preferred_areas": picked})
}

// pick turns ids into areas, in the order given. Each must be active, or already on the profile.
func (a *PreferredAreasApi) pick(ctx context.Context, me primitive.ObjectID, ids []string) ([]PreferredArea, error) {
	out := []PreferredArea{}
	if len(ids) > MaxPreferredAreas {
		return nil, ErrPreferredAreasTooMany
	}
	if len(ids) == 0 {
		return out, nil
	}
	oids := make([]primitive.ObjectID, len(ids))
	for i, s := range ids {
		id, err := primitive.ObjectIDFromHex(s)
		if err != nil {
			return nil, ErrPreferredAreaInvalid
		}
		oids[i] = id
	}

	known := map[primitive.ObjectID]PreferredArea{}
	var u User
	if err := a.users.FindOne(ctx, bson.M{"_id": me}, options.FindOne().SetProjection(bson.M{"preferred_areas": 1})).Decode(&u); err != nil {
		return nil, err
	}
	for _, p := range u.PreferredAreas {
		known[p.AreaID] = p
	}
	found, err := a.areas.FindActive(ctx, oids)
	if err != nil {
		return nil, err
	}
	cityIDs := make([]primitive.ObjectID, 0, len(found))
	for _, f := range found {
		cityIDs = append(cityIDs, f.CityID)
	}
	cur, err := a.cities.Find(ctx, bson.M{"_id": bson.M{"$in": cityIDs}}, options.Find().SetProjection(bson.M{"name": 1}))
	if err != nil {
		return nil, err
	}
	var cities []city.City
	if err := cur.All(ctx, &cities); err != nil {
		return nil, err
	}
	cityName := map[primitive.ObjectID]string{}
	for _, c := range cities {
		cityName[c.ID] = c.Name
	}
	for _, f := range found {
		known[f.ID] = PreferredArea{AreaID: f.ID, Name: f.Name, CityID: f.CityID, CityName: cityName[f.CityID]}
	}

	seen := map[primitive.ObjectID]bool{}
	for _, id := range oids {
		p, ok := known[id]
		if !ok {
			return nil, ErrPreferredAreaInvalid
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, p)
		}
	}
	return out, nil
}
