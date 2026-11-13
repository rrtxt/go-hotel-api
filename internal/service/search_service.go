package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"rrtxt/go-hotel-api/internal/apperror"
	"rrtxt/go-hotel-api/internal/cache"
	"rrtxt/go-hotel-api/internal/models"
	"rrtxt/go-hotel-api/internal/repository"

	"github.com/shopspring/decimal"
)

const maxStayNights = 30

const (
	searchCacheTTL = 5 * time.Minute
	// Empty results expire sooner, so newly added prices show up quickly.
	emptySearchCacheTTL = time.Minute
)

type SearchService struct {
	hotelRepo repository.HotelRepo
	cityRepo  repository.CityRepo
	cache     cache.SearchCache
	timeout   time.Duration
}

func NewSearchService(hotelRepo repository.HotelRepo, cityRepo repository.CityRepo, cache cache.SearchCache, timeout time.Duration) SearchService {
	return SearchService{hotelRepo: hotelRepo, cityRepo: cityRepo, cache: cache, timeout: timeout}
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

	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	cities, err := s.cityRepo.FindAllByNameLike(ctx, location)
	if err != nil {
		return nil, 0, searchError(ctx, fmt.Errorf("find cities: %w", err))
	}
	if len(cities) == 0 {
		return []models.HotelSearchResponse{}, 0, nil
	}

	cityNames := make(map[int64]string, len(cities))
	cityIDs := make([]int64, 0, len(cities))
	for _, city := range cities {
		cityNames[city.ID] = city.Name
		cityIDs = append(cityIDs, city.ID)
	}

	hotels, err := s.pricedHotels(ctx, models.HotelSearchFilter{
		CityIDs:  cityIDs,
		CheckIn:  query.CheckIn,
		CheckOut: query.CheckOut,
		Nights:   nights,
	})
	if err != nil {
		return nil, 0, searchError(ctx, fmt.Errorf("search hotels: %w", err))
	}

	hotels = filterByAvgPrice(hotels, minPrice, maxPrice)
	if sortOrder == models.SortOrderDesc {
		sortByAvgPriceDesc(hotels)
	}

	total := int64(len(hotels))
	page := paginate(hotels, query.Page, query.Limit)

	responses := make([]models.HotelSearchResponse, 0, len(page))
	for _, hotel := range page {
		responses = append(responses, hotel.Response(nights, cityNames[hotel.CityID]))
	}

	return responses, total, nil
}

// pricedHotels returns every priced hotel for the filter, sorted by average
// nightly price ascending, from the cache when it can. Cache failures are only
// logged: the search falls back to Postgres.
func (s *SearchService) pricedHotels(ctx context.Context, filter models.HotelSearchFilter) ([]models.HotelSearchResult, error) {
	key := cache.SearchKey{CityIDs: filter.CityIDs, CheckIn: filter.CheckIn, CheckOut: filter.CheckOut}

	hotels, ok, err := s.cache.Get(ctx, key)
	if err != nil {
		log.Printf("get search cache failed: %v", err)
	}
	if ok {
		return hotels, nil
	}

	hotels, err = s.hotelRepo.Search(ctx, filter)
	if err != nil {
		return nil, err
	}

	ttl := searchCacheTTL
	if len(hotels) == 0 {
		ttl = emptySearchCacheTTL
	}
	if err := s.cache.Set(ctx, key, hotels, ttl); err != nil {
		log.Printf("put search cache failed: %v", err)
	}

	return hotels, nil
}

func searchError(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return apperror.Timeout("search took too long, please try again").Wrap(err)
	}
	return err
}

func filterByAvgPrice(hotels []models.HotelSearchResult, minPrice, maxPrice *decimal.Decimal) []models.HotelSearchResult {
	if minPrice == nil && maxPrice == nil {
		return hotels
	}

	filtered := make([]models.HotelSearchResult, 0, len(hotels))
	for _, hotel := range hotels {
		if minPrice != nil && hotel.AvgNightlyPrice.LessThan(*minPrice) {
			continue
		}
		if maxPrice != nil && hotel.AvgNightlyPrice.GreaterThan(*maxPrice) {
			continue
		}
		filtered = append(filtered, hotel)
	}
	return filtered
}

// sortByAvgPriceDesc sorts by price descending while keeping ties in id order,
// the same order the search query used for price_desc.
func sortByAvgPriceDesc(hotels []models.HotelSearchResult) {
	slices.SortFunc(hotels, func(a, b models.HotelSearchResult) int {
		if c := b.AvgNightlyPrice.Cmp(a.AvgNightlyPrice); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
}

func paginate(hotels []models.HotelSearchResult, page, limit int) []models.HotelSearchResult {
	offset := (page - 1) * limit
	if offset >= len(hotels) {
		return nil
	}
	return hotels[offset:min(offset+limit, len(hotels))]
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
