package city

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// The client's markets of 16 Dec 2026, with their areas as the client wrote them. cmd/load_locations
// puts them in the database.

//go:embed client_locations.json
var clientLocationsJSON []byte

type Market struct {
	Name string `json:"name"`
	// Aliases are other names for the same city: they find the city to reuse, and keep job search
	// and job alerts working for people who have the old name on their profile
	Aliases  []string `json:"aliases"`
	State    string   `json:"state"`
	Cluster  string   `json:"cluster"`
	Coverage string   `json:"coverage"`
	Areas    []string `json:"areas"`
}

func ClientLocations() ([]Market, error) {
	var markets []Market
	err := json.Unmarshal(clientLocationsJSON, &markets)
	return markets, err
}

// LoadReport says what a load did, or would do on a dry run
type LoadReport struct {
	Added      []string // new cities
	Reused     []string // cities that were there already, "Gurgaon -> Gurugram" when renamed
	TurnedOff  []string
	AreasAdded int
}

// LoadClientLocations makes the client's markets the only active cities and adds their areas.
// Other cities are switched off, never deleted. Without write it only reports. Running it again
// changes nothing, and keeps area names and switches an admin has changed since.
func LoadClientLocations(ctx context.Context, db *mongo.Database, write bool) (*LoadReport, error) {
	markets, err := ClientLocations()
	if err != nil {
		return nil, err
	}
	cities, areas := db.Collection("cities"), db.Collection(areasCollection)
	var existing []City
	cur, err := cities.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}))
	if err != nil {
		return nil, err
	}
	if err := cur.All(ctx, &existing); err != nil {
		return nil, err
	}
	if write {
		if _, err := areas.Indexes().CreateMany(ctx, areaIndexes); err != nil {
			return nil, err
		}
	}

	out := &LoadReport{}
	keep := map[primitive.ObjectID]bool{}
	for _, m := range markets {
		now := time.Now()
		set := bson.M{"name": m.Name, "state": m.State, "country": "India", "active": true, "cluster": m.Cluster,
			"coverage": m.Coverage, "aliases": m.Aliases, "updated_at": now}
		var id primitive.ObjectID
		if old := findMarket(existing, m); old != nil {
			id = old.ID
			line := m.Name
			if was := strings.TrimSpace(old.Name); was != m.Name {
				line = was + " -> " + m.Name
			}
			out.Reused = append(out.Reused, line)
			if write {
				if _, err := cities.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": set}); err != nil {
					return out, err
				}
			}
		} else {
			id = primitive.NewObjectID()
			out.Added = append(out.Added, m.Name)
			if write {
				set["_id"], set["created_at"] = id, now
				if _, err := cities.InsertOne(ctx, set); err != nil {
					return out, err
				}
			}
		}
		keep[id] = true
		n, err := loadAreas(ctx, areas, id, m.Areas, write)
		out.AreasAdded += n
		if err != nil {
			return out, err
		}
	}

	// Last, so a load that stops half way never leaves the site without its cities
	for _, c := range existing {
		if keep[c.ID] || !c.Active {
			continue
		}
		out.TurnedOff = append(out.TurnedOff, strings.TrimSpace(c.Name))
		if write {
			if _, err := cities.UpdateOne(ctx, bson.M{"_id": c.ID}, bson.M{"$set": bson.M{"active": false, "updated_at": time.Now()}}); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}

// findMarket is the stored city a market is: by its own name first, then by another name for it
func findMarket(cities []City, m Market) *City {
	for _, name := range append([]string{m.Name}, m.Aliases...) {
		for i := range cities {
			if nameKey(cities[i].Name) == nameKey(name) {
				return &cities[i]
			}
		}
	}
	return nil
}

// loadAreas adds the areas the city doesn't have yet
func loadAreas(ctx context.Context, coll *mongo.Collection, cityID primitive.ObjectID, names []string, write bool) (int, error) {
	var have []Area
	cur, err := coll.Find(ctx, bson.M{"city_id": cityID})
	if err != nil {
		return 0, err
	}
	if err := cur.All(ctx, &have); err != nil {
		return 0, err
	}
	known := map[string]bool{}
	for _, a := range have {
		known[a.NameKey], known[a.LoadKey] = true, true
	}
	now := time.Now()
	var docs []any
	for i, n := range names {
		key := nameKey(n)
		if known[key] {
			continue
		}
		known[key] = true
		docs = append(docs, Area{ID: primitive.NewObjectID(), CityID: cityID, Name: cleanName(n), NameKey: key, LoadKey: key,
			Active: true, SortOrder: i + 1, CreatedAt: now, UpdatedAt: now})
	}
	if len(docs) == 0 || !write {
		return len(docs), nil
	}
	_, err = coll.InsertMany(ctx, docs)
	return len(docs), err
}

// BackupCities writes every stored city, with all its fields, as a JSON list (MongoDB extended JSON)
func BackupCities(ctx context.Context, db *mongo.Database, w io.Writer) (int, error) {
	cur, err := db.Collection("cities").Find(ctx, bson.M{})
	if err != nil {
		return 0, err
	}
	var docs []bson.D
	if err := cur.All(ctx, &docs); err != nil {
		return 0, err
	}
	lines := make([]string, len(docs))
	for i, d := range docs {
		b, err := bson.MarshalExtJSON(d, true, false)
		if err != nil {
			return 0, err
		}
		lines[i] = string(b)
	}
	_, err = fmt.Fprintf(w, "[\n%s\n]\n", strings.Join(lines, ",\n"))
	return len(docs), err
}
