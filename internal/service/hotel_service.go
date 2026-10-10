package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"rrtxt/go-hotel-api/internal/apperror"
	"rrtxt/go-hotel-api/internal/models"
	"rrtxt/go-hotel-api/internal/repository"
)

type HotelService struct {
	repo     repository.HotelRepo
	cityRepo repository.CityRepo
}

func NewHotelService(repo repository.HotelRepo, cityRepo repository.CityRepo) HotelService {
	return HotelService{repo: repo, cityRepo: cityRepo}
}

func (s *HotelService) Get(ctx context.Context, query models.ListHotelsQuery) ([]models.HotelResponse, int64, error) {
	filter := models.HotelFilter{
		CityID: query.CityID,
		Limit:  query.Limit,
		Offset: (query.Page - 1) * query.Limit,
	}

	hotels, total, err := s.repo.FindAll(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("find all hotels: %w", err)
	}

	responses := make([]models.HotelResponse, 0, len(hotels))
	for _, hotel := range hotels {
		responses = append(responses, hotel.Response())
	}

	return responses, total, nil
}

func (s *HotelService) GetByID(ctx context.Context, id int64) (models.HotelResponse, error) {
	hotel, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return models.HotelResponse{}, fmt.Errorf("get hotel %d: %w", id, err)
	}

	return hotel.Response(), nil
}

func (s *HotelService) Create(ctx context.Context, req models.CreateHotelRequest) (models.HotelResponse, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return models.HotelResponse{}, apperror.BadRequest("name must not be blank")
	}

	if err := s.ensureCityExists(ctx, req.CityID); err != nil {
		return models.HotelResponse{}, fmt.Errorf("create hotel: %w", err)
	}

	hotel, err := s.repo.Create(ctx, name, req.CityID)
	if err != nil {
		return models.HotelResponse{}, fmt.Errorf("create hotel: %w", err)
	}

	return hotel.Response(), nil
}

func (s *HotelService) Update(ctx context.Context, id int64, req models.UpdateHotelRequest) (models.HotelResponse, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return models.HotelResponse{}, apperror.BadRequest("name must not be blank")
	}

	if err := s.ensureCityExists(ctx, req.CityID); err != nil {
		return models.HotelResponse{}, fmt.Errorf("update hotel %d: %w", id, err)
	}

	hotel, err := s.repo.Update(ctx, id, name, req.CityID)
	if err != nil {
		return models.HotelResponse{}, fmt.Errorf("update hotel %d: %w", id, err)
	}

	return hotel.Response(), nil
}

func (s *HotelService) Delete(ctx context.Context, id int64) error {
	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return fmt.Errorf("delete hotel %d: %w", id, err)
	}

	return nil
}

func (s *HotelService) ensureCityExists(ctx context.Context, cityID int64) error {
	_, err := s.cityRepo.FindByID(ctx, cityID)
	if errors.Is(err, apperror.ErrNotFound) {
		return apperror.BadRequest("city not found").Wrap(err)
	}

	return err
}
