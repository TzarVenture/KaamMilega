package city

import (
	"context"
	"strings"

	"km-backend/internal/common/apperr"
)

var ErrClusterInvalid = apperr.New("CITY_CLUSTER_INVALID", "Please choose North or West, or leave the cluster empty.")

func validCluster(c string) bool { return c == "" || c == ClusterNorth || c == ClusterWest }

type CityService struct {
	repo CityRepository
}

func NewCityService(repo CityRepository) *CityService {
	return &CityService{repo: repo}
}

func (s *CityService) CreateCity(ctx context.Context, req *CreateCityRequest) (*City, error) {
	if !validCluster(req.Cluster) {
		return nil, ErrClusterInvalid
	}
	city := &City{
		Name:     req.Name,
		State:    req.State,
		Country:  req.Country,
		Cluster:  req.Cluster,
		Coverage: strings.TrimSpace(req.Coverage),
		Active:   true,
	}
	return s.repo.Create(ctx, city)
}

func (s *CityService) GetCities(ctx context.Context, filter CityFilter) ([]City, int64, error) {
	return s.repo.FindCities(ctx, filter)
}

func (s *CityService) GetCity(ctx context.Context, id string) (*City, error) {
	return s.repo.FindByID(ctx, id)
}

func (s *CityService) UpdateCity(ctx context.Context, id string, req *UpdateCityRequest) (*City, error) {
	city, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if city == nil {
		return nil, ErrCityNotFound
	}

	if req.Name != "" {
		city.Name = req.Name
	}
	if req.State != "" {
		city.State = req.State
	}
	if req.Country != "" {
		city.Country = req.Country
	}
	if req.Active != nil {
		city.Active = *req.Active
	}
	if req.Cluster != nil {
		if !validCluster(*req.Cluster) {
			return nil, ErrClusterInvalid
		}
		city.Cluster = *req.Cluster
	}
	if req.Coverage != nil {
		city.Coverage = *req.Coverage
	}

	return s.repo.Update(ctx, id, city)
}

func (s *CityService) DeleteCity(ctx context.Context, id string) error {
	return s.repo.Delete(ctx, id)
}
