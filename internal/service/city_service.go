package service

import (
	"context"
	"fmt"
	"strings"

	"rrtxt/go-hotel-api/internal/apperror"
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

func (s *CityService) GetByID(ctx context.Context, id int64) (models.CityResponse, error) {
	city, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return models.CityResponse{}, fmt.Errorf("get city %d: %w", id, err)
	}

	return city.Response(), nil
}

func (s *CityService) Create(ctx context.Context, req models.CreateCityRequest) (models.CityResponse, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return models.CityResponse{}, apperror.BadRequest("name must not be blank")
	}

	city, err := s.repo.Create(ctx, name)
	if err != nil {
		return models.CityResponse{}, fmt.Errorf("create city: %w", err)
	}

	return city.Response(), nil
}

func (s *CityService) Update(ctx context.Context, id int64, req models.UpdateCityRequest) (models.CityResponse, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return models.CityResponse{}, apperror.BadRequest("name must not be blank")
	}

	city, err := s.repo.Update(ctx, id, name)
	if err != nil {
		return models.CityResponse{}, fmt.Errorf("update city %d: %w", id, err)
	}

	return city.Response(), nil
}

func (s *CityService) Delete(ctx context.Context, id int64) error {
	if _, err := s.repo.FindByID(ctx, id); err != nil {
		return fmt.Errorf("delete city %d: %w", id, err)
	}

	hasHotels, err := s.repo.HasActiveHotels(ctx, id)
	if err != nil {
		return fmt.Errorf("delete city %d: check hotels: %w", id, err)
	}
	if hasHotels {
		return apperror.Conflict("city still has hotels")
	}

	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return fmt.Errorf("delete city %d: %w", id, err)
	}

	return nil
}
