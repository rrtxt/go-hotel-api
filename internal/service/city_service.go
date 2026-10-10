package service

import (
	"context"
	"fmt"

	"rrtxt/go-hotel-api/internal/models"
	"rrtxt/go-hotel-api/internal/repository"
)

type CityService struct {
	repo repository.CityRepo
}

func NewCityService(repo repository.CityRepo) CityService {
	return CityService{repo: repo}
}

func (s *CityService) Get(ctx context.Context) ([]models.CityResponse, error) {
	cities, err := s.repo.FindAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("find all cities: %w", err)
	}

	responses := make([]models.CityResponse, 0, len(cities))
	for _, city := range cities {
		responses = append(responses, city.Response())
	}

	return responses, nil
}
