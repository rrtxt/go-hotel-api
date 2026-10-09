package service

import (
	"context"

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
		return nil, err
	}

	var responses []models.CityResponse
	for _, city := range cities {
		response := city.Response()
		responses = append(responses, response)
	}

	return responses, nil
}
