package city

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"km-backend/internal/common/apperr"
	"km-backend/internal/database"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Areas are the industrial areas, sectors and localities inside a city. They are kept in MongoDB
// next to cities and jobs, because both refer to them by id.

const (
	areasCollection = "city_areas"
	AreaNameMax     = 100
)

var (
	ErrCityNotFound    = apperr.New("CITY_NOT_FOUND", "We couldn't find that city.")
	ErrAreaNotFound    = apperr.New("AREA_NOT_FOUND", "We couldn't find that area.")
	ErrAreaNameInvalid = apperr.New("AREA_NAME_INVALID", "Please enter an area name of up to 100 letters.")
	ErrAreaExists      = apperr.New("AREA_EXISTS", "This city already has an area with that name.")
)

type Area struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	CityID    primitive.ObjectID `bson:"city_id" json:"city_id"`
	Name      string             `bson:"name" json:"name"`
	Active    bool               `bson:"active" json:"active"`
	SortOrder int                `bson:"sort_order" json:"sort_order"`
	CreatedAt time.Time          `bson:"created_at" json:"created_at"`
	UpdatedAt time.Time          `bson:"updated_at" json:"updated_at"`
	// NameKey is the name in lower case, unique inside a city
	NameKey string `bson:"name_key" json:"-"`
	// LoadKey is the name the area was loaded with, so loading the client's list again doesn't
	// add back an area an admin has renamed since
	LoadKey string `bson:"load_key,omitempty" json:"-"`
}

type AreaFilter struct {
	Search     string
	ActiveOnly bool
}

// AreaChange is an admin's edit; nil leaves a field as it is
type AreaChange struct {
	Name      *string `json:"name"`
	Active    *bool   `json:"active"`
	SortOrder *int    `json:"sort_order"`
}

type AreaRepository struct {
	coll  *mongo.Collection
	jobs  *mongo.Collection
	users *mongo.Collection
}

var areaIndexes = []mongo.IndexModel{
	{Keys: bson.D{{Key: "city_id", Value: 1}, {Key: "name_key", Value: 1}}, Options: options.Index().SetUnique(true)},
}

func NewAreaRepository(db *database.MongodbDB) *AreaRepository {
	coll := db.DB.Collection(areasCollection)
	database.SyncIndexesInBackground(coll, areaIndexes)
	return &AreaRepository{coll: coll, jobs: db.DB.Collection("jobs"), users: db.DB.Collection("users")}
}

func cleanName(s string) string { return strings.Join(strings.Fields(s), " ") }
func nameKey(s string) string   { return strings.ToLower(cleanName(s)) }

// List gives a city's areas in their set order
func (r *AreaRepository) List(ctx context.Context, cityID primitive.ObjectID, f AreaFilter) ([]Area, error) {
	q := bson.M{"city_id": cityID}
	if f.ActiveOnly {
		q["active"] = true
	}
	if s := nameKey(f.Search); s != "" {
		q["name_key"] = primitive.Regex{Pattern: regexp.QuoteMeta(s)}
	}
	cur, err := r.coll.Find(ctx, q, options.Find().SetSort(bson.D{{Key: "sort_order", Value: 1}, {Key: "name_key", Value: 1}}))
	if err != nil {
		return nil, err
	}
	areas := []Area{}
	return areas, cur.All(ctx, &areas)
}

// FindArea gives one area, or nil when there is none with that id
func (r *AreaRepository) FindArea(ctx context.Context, id primitive.ObjectID) (*Area, error) {
	var a Area
	err := r.coll.FindOne(ctx, bson.M{"_id": id}).Decode(&a)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// FindActive gives the active areas among ids, in no set order
func (r *AreaRepository) FindActive(ctx context.Context, ids []primitive.ObjectID) ([]Area, error) {
	areas := []Area{}
	if len(ids) == 0 {
		return areas, nil
	}
	cur, err := r.coll.Find(ctx, bson.M{"_id": bson.M{"$in": ids}, "active": true})
	if err != nil {
		return nil, err
	}
	return areas, cur.All(ctx, &areas)
}

// Add puts a new area at the end of the city's list
func (r *AreaRepository) Add(ctx context.Context, cityID primitive.ObjectID, name string) (*Area, error) {
	name = cleanName(name)
	if n := utf8.RuneCountInString(name); n == 0 || n > AreaNameMax {
		return nil, ErrAreaNameInvalid
	}
	var last Area
	err := r.coll.FindOne(ctx, bson.M{"city_id": cityID}, options.FindOne().SetSort(bson.D{{Key: "sort_order", Value: -1}})).Decode(&last)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, err
	}
	now := time.Now()
	a := &Area{ID: primitive.NewObjectID(), CityID: cityID, Name: name, NameKey: nameKey(name), Active: true,
		SortOrder: last.SortOrder + 1, CreatedAt: now, UpdatedAt: now}
	if _, err := r.coll.InsertOne(ctx, a); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, ErrAreaExists
		}
		return nil, err
	}
	return a, nil
}

// Update applies an admin's edit. A new name is copied to the jobs in the area
// and to the people who chose it.
func (r *AreaRepository) Update(ctx context.Context, id primitive.ObjectID, ch AreaChange) (*Area, error) {
	set := bson.M{"updated_at": time.Now()}
	if ch.Name != nil {
		name := cleanName(*ch.Name)
		if n := utf8.RuneCountInString(name); n == 0 || n > AreaNameMax {
			return nil, ErrAreaNameInvalid
		}
		set["name"], set["name_key"] = name, nameKey(name)
	}
	if ch.Active != nil {
		set["active"] = *ch.Active
	}
	if ch.SortOrder != nil {
		set["sort_order"] = *ch.SortOrder
	}
	var a Area
	err := r.coll.FindOneAndUpdate(ctx, bson.M{"_id": id}, bson.M{"$set": set},
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&a)
	switch {
	case errors.Is(err, mongo.ErrNoDocuments):
		return nil, ErrAreaNotFound
	case mongo.IsDuplicateKeyError(err):
		return nil, ErrAreaExists
	case err != nil:
		return nil, err
	}
	if ch.Name != nil {
		if _, err := r.jobs.UpdateMany(ctx, bson.M{"area_id": id}, bson.M{"$set": bson.M{"area_name": a.Name}}); err != nil {
			return nil, err
		}
		if _, err := r.users.UpdateMany(ctx, bson.M{"preferred_areas.area_id": id}, bson.M{"$set": bson.M{"preferred_areas.$[a].name": a.Name}},
			options.Update().SetArrayFilters(options.ArrayFilters{Filters: []any{bson.M{"a.area_id": id}}})); err != nil {
			return nil, err
		}
	}
	return &a, nil
}

// SwitchOffCity switches off every area of a city, when the city is removed
func (r *AreaRepository) SwitchOffCity(ctx context.Context, cityID primitive.ObjectID) error {
	_, err := r.coll.UpdateMany(ctx, bson.M{"city_id": cityID}, bson.M{"$set": bson.M{"active": false, "updated_at": time.Now()}})
	return err
}
