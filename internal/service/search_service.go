package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"rrtxt/go-hotel-api/internal/apperror"
	"rrtxt/go-hotel-api/internal/cache"
	"rrtxt/go-hotel-api/internal/models"
	"rrtxt/go-hotel-api/internal/repository"

	"github.com/shopspring/decimal"
)

const maxStayNights = 30

type SearchService struct {
	hotelRepo repository.HotelRepo
	cache     cache.SearchCache
	timeout   time.Duration
}

func NewSearchService(hotelRepo repository.HotelRepo, cache cache.SearchCache, timeout time.Duration) SearchService {
	return SearchService{hotelRepo: hotelRepo, cache: cache, timeout: timeout}
}

func (s *SearchService) SearchHotels(ctx context.Context, query models.SearchHotelsQuery) ([]models.HotelSearchResponse, int64, error) {
	location := strings.TrimSpace(query.Location)
	if location == "" {
		return nil, 0, apperror.BadRequest("location must not be blank")
	}

	checkIn, err := parseDate("check_in", query.CheckIn)
	if err != nil {
		return nil, 0, err
	}
	checkOut, err := parseDate("check_out", query.CheckOut)
	if err != nil {
		return nil, 0, err
	}

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if checkIn.Before(today) {
		return nil, 0, apperror.BadRequest("check_in must not be in the past")
	}
	if !checkOut.After(checkIn) {
		return nil, 0, apperror.BadRequest("check_out must be after check_in")
	}

	nights := int(checkOut.Sub(checkIn).Hours() / 24)
	if nights > maxStayNights {
		return nil, 0, apperror.BadRequest(fmt.Sprintf("stay must not exceed %d nights", maxStayNights))
	}

	minPrice, err := parsePriceFilter("min_price", query.MinPrice)
	if err != nil {
		return nil, 0, err
	}
	maxPrice, err := parsePriceFilter("max_price", query.MaxPrice)
	if err != nil {
		return nil, 0, err
	}
	if minPrice != nil && maxPrice != nil && minPrice.GreaterThan(*maxPrice) {
		return nil, 0, apperror.BadRequest("min_price must not be greater than max_price")
	}

	sortOrder := models.SortOrderAsc
	if query.Sort == models.SortPriceDesc {
		sortOrder = models.SortOrderDesc
	}

	filter := models.HotelSearchFilter{
		Location:  location,
		CheckIn:   query.CheckIn,
		CheckOut:  query.CheckOut,
		Nights:    nights,
		MinPrice:  minPrice,
		MaxPrice:  maxPrice,
		SortOrder: sortOrder,
		Limit:     query.Limit,
		Offset:    (query.Page - 1) * query.Limit,
	}

	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	cacheData, err := s.cache.Get(ctx, query)
	if err != nil {
		log.Printf("Fetch cache failed: %v", err)
	}

	var results []models.HotelSearchResult
	var total int64
	if cacheData != nil {
		results = cacheData.Results
		total = cacheData.Count

	} else {
		results, total, err = s.hotelRepo.Search(ctx, filter)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, 0, apperror.Timeout("search took too long, please try again").Wrap(err)
		}
		if err != nil {
			return nil, 0, fmt.Errorf("search hotels: %w", err)
		}

		err := s.cache.Set(ctx, query, results, total, 300*time.Second)
		if err != nil {
			log.Printf("put cache failed: %v", err)
		}
	}

	responses := make([]models.HotelSearchResponse, 0, len(results))
	for _, result := range results {
		responses = append(responses, result.Response(nights))
	}

	return responses, total, nil
}

func parsePriceFilter(field, value string) (*decimal.Decimal, error) {
	if value == "" {
		return nil, nil
	}

	price, err := decimal.NewFromString(value)
	if err != nil {
		return nil, apperror.BadRequest(field + " must be a number").Wrap(err)
	}
	if price.IsNegative() {
		return nil, apperror.BadRequest(field + " must not be negative")
	}

	return &price, nil
}
