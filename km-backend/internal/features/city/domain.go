package city

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Clusters are the client's sales regions
const (
	ClusterNorth = "north"
	ClusterWest  = "west"
)

type City struct {
	ID      primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Name    string             `bson:"name" json:"name"`
	State   string             `bson:"state" json:"state"`
	Country string             `bson:"country" json:"country"`
	Active  bool               `bson:"active" json:"active"`
	// Cluster is the sales region ("north" or "west"); only admins see it
	Cluster string `bson:"cluster,omitempty" json:"cluster,omitempty"`
	// Coverage says what kind of work the city has, e.g. "Industrial + logistics"
	Coverage string `bson:"coverage,omitempty" json:"coverage,omitempty"`
	// Aliases are other names people know the city by (Gurgaon for Gurugram)
	Aliases        []string  `bson:"aliases,omitempty" json:"aliases,omitempty"`
	Vacancies      string    `bson:"vacancies,omitempty" json:"vacancies"`
	JobsCount      int       `bson:"jobs_count,omitempty" json:"jobs_count"`
	TotalVacancies int       `bson:"total_vacancies,omitempty" json:"total_vacancies"`
	CreatedAt      time.Time `bson:"created_at" json:"created_at"`
	UpdatedAt      time.Time `bson:"updated_at" json:"updated_at"`
}

type CreateCityRequest struct {
	Name     string `json:"name" validate:"required"`
	State    string `json:"state"`
	Country  string `json:"country"`
	Cluster  string `json:"cluster"`
	Coverage string `json:"coverage"`
}

type UpdateCityRequest struct {
	Name    string `json:"name"`
	State   string `json:"state"`
	Country string `json:"country"`
	Active  *bool  `json:"active"`
	// Empty clears them; left out keeps them
	Cluster  *string `json:"cluster"`
	Coverage *string `json:"coverage"`
}

type CityFilter struct {
	Search     string
	Page       int
	Limit      int
	ActiveOnly bool
}
