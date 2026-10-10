package service

import (
	"context"
	"fmt"
	"time"

	"rrtxt/go-hotel-api/internal/apperror"
	"rrtxt/go-hotel-api/internal/models"
	"rrtxt/go-hotel-api/internal/repository"

	"github.com/shopspring/decimal"
)

const (
	defaultPriceRangeDays = 30
	maxPriceRangeDays     = 366
)

var maxPrice = decimal.New(1, 10)

type HotelPriceService struct {
	repo      repository.HotelPriceRepo
	hotelRepo repository.HotelRepo
}

func NewHotelPriceService(repo repository.HotelPriceRepo, hotelRepo repository.HotelRepo) HotelPriceService {
	return HotelPriceService{repo: repo, hotelRepo: hotelRepo}
}

func (s *HotelPriceService) Get(ctx context.Context, hotelID int64, query models.ListHotelPricesQuery) ([]models.HotelDailyPriceResponse, error) {
	from := time.Now()
	if query.From != "" {
		parsed, err := parseDate("from", query.From)
		if err != nil {
			return nil, err
		}
		from = parsed
	}

	to := from.AddDate(0, 0, defaultPriceRangeDays-1)
	if query.To != "" {
		parsed, err := parseDate("to", query.To)
		if err != nil {
			return nil, err
		}
		to = parsed
	}

	if err := validateDateRange("from", "to", from, to); err != nil {
		return nil, err
	}

	if _, err := s.hotelRepo.FindByID(ctx, hotelID); err != nil {
		return nil, fmt.Errorf("get prices for hotel %d: %w", hotelID, err)
	}

	prices, err := s.repo.FindByDateRange(ctx, hotelID, from.Format(models.DateLayout), to.Format(models.DateLayout))
	if err != nil {
		return nil, fmt.Errorf("get prices for hotel %d: %w", hotelID, err)
	}

	return toPriceResponses(prices), nil
}

func (s *HotelPriceService) GetByDate(ctx context.Context, hotelID int64, date string) (models.HotelDailyPriceResponse, error) {
	if _, err := parseDate("date", date); err != nil {
		return models.HotelDailyPriceResponse{}, err
	}

	if _, err := s.hotelRepo.FindByID(ctx, hotelID); err != nil {
		return models.HotelDailyPriceResponse{}, fmt.Errorf("get price for hotel %d on %s: %w", hotelID, date, err)
	}

	price, err := s.repo.FindByDate(ctx, hotelID, date)
	if err != nil {
		return models.HotelDailyPriceResponse{}, fmt.Errorf("get price for hotel %d on %s: %w", hotelID, date, err)
	}

	return price.Response(), nil
}

func (s *HotelPriceService) Upsert(ctx context.Context, hotelID int64, date string, req models.UpsertHotelPriceRequest) (models.HotelDailyPriceResponse, error) {
	if _, err := parseDate("date", date); err != nil {
		return models.HotelDailyPriceResponse{}, err
	}
	if err := validatePrice(*req.Price); err != nil {
		return models.HotelDailyPriceResponse{}, err
	}

	if _, err := s.hotelRepo.FindByID(ctx, hotelID); err != nil {
		return models.HotelDailyPriceResponse{}, fmt.Errorf("upsert price for hotel %d on %s: %w", hotelID, date, err)
	}

	price, err := s.repo.Upsert(ctx, hotelID, date, *req.Price)
	if err != nil {
		return models.HotelDailyPriceResponse{}, fmt.Errorf("upsert price for hotel %d on %s: %w", hotelID, date, err)
	}

	return price.Response(), nil
}

func (s *HotelPriceService) BulkUpsert(ctx context.Context, hotelID int64, req models.BulkUpsertHotelPriceRequest) ([]models.HotelDailyPriceResponse, error) {
	start, err := parseDate("start_date", req.StartDate)
	if err != nil {
		return nil, err
	}
	end, err := parseDate("end_date", req.EndDate)
	if err != nil {
		return nil, err
	}
	if err := validateDateRange("start_date", "end_date", start, end); err != nil {
		return nil, err
	}
	if err := validatePrice(*req.Price); err != nil {
		return nil, err
	}

	if _, err := s.hotelRepo.FindByID(ctx, hotelID); err != nil {
		return nil, fmt.Errorf("bulk upsert prices for hotel %d: %w", hotelID, err)
	}

	prices, err := s.repo.UpsertRange(ctx, hotelID, req.StartDate, req.EndDate, *req.Price)
	if err != nil {
		return nil, fmt.Errorf("bulk upsert prices for hotel %d: %w", hotelID, err)
	}

	return toPriceResponses(prices), nil
}

func (s *HotelPriceService) Delete(ctx context.Context, hotelID int64, date string) error {
	if _, err := parseDate("date", date); err != nil {
		return err
	}

	if _, err := s.hotelRepo.FindByID(ctx, hotelID); err != nil {
		return fmt.Errorf("delete price for hotel %d on %s: %w", hotelID, date, err)
	}

	if err := s.repo.Delete(ctx, hotelID, date); err != nil {
		return fmt.Errorf("delete price for hotel %d on %s: %w", hotelID, date, err)
	}

	return nil
}

func toPriceResponses(prices []models.HotelDailyPrice) []models.HotelDailyPriceResponse {
	responses := make([]models.HotelDailyPriceResponse, 0, len(prices))
	for _, price := range prices {
		responses = append(responses, price.Response())
	}
	return responses
}

func parseDate(field, value string) (time.Time, error) {
	date, err := time.Parse(models.DateLayout, value)
	if err != nil {
		return time.Time{}, apperror.BadRequest(field + " must be a date in YYYY-MM-DD format").Wrap(err)
	}
	return date, nil
}

func validateDateRange(fromField, toField string, from, to time.Time) error {
	fromDay := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	toDay := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)

	if toDay.Before(fromDay) {
		return apperror.BadRequest(fmt.Sprintf("%s must not be before %s", toField, fromField))
	}

	days := int(toDay.Sub(fromDay).Hours()/24) + 1
	if days > maxPriceRangeDays {
		return apperror.BadRequest(fmt.Sprintf("date range must not exceed %d days", maxPriceRangeDays))
	}

	return nil
}

func validatePrice(price decimal.Decimal) error {
	if price.IsNegative() {
		return apperror.BadRequest("price must not be negative")
	}
	if !price.Equal(price.Round(2)) {
		return apperror.BadRequest("price must have at most 2 decimal places")
	}
	if price.GreaterThanOrEqual(maxPrice) {
		return apperror.BadRequest("price must be less than " + maxPrice.String())
	}
	return nil
}
