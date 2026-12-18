package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"math"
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
	nightPriceCacheTTL      = 5 * time.Minute
	emptyNightPriceCacheTTL = time.Minute
	// Cache writes are detached from the request context.
	nightPriceCacheWriteTimeout = 500 * time.Millisecond
)

type SearchLimits struct {
	Timeout time.Duration
	// MaxDBQueries must stay below the pool size.
	MaxDBQueries int
	QueueTimeout time.Duration
}

type SearchService struct {
	hotelRepo repository.HotelRepo
	cities    *cache.CityCache
	hotels    *cache.HotelCache
	prices    cache.NightPriceCache
	limits    SearchLimits
	dbSlots   chan struct{}
}

func NewSearchService(hotelRepo repository.HotelRepo, cities *cache.CityCache, hotels *cache.HotelCache, prices cache.NightPriceCache, limits SearchLimits) SearchService {
	return SearchService{
		hotelRepo: hotelRepo,
		cities:    cities,
		hotels:    hotels,
		prices:    prices,
		limits:    limits,
		dbSlots:   make(chan struct{}, limits.MaxDBQueries),
	}
}

// pricedHotel is one hotel priced for every night of a stay, in minor units.
type pricedHotel struct {
	ID       int64
	Name     string
	CityID   int64
	Total    int64
	AvgPrice int64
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

	cities := s.cities.FindAllByNameLike(location)
	if len(cities) == 0 {
		return []models.HotelSearchResponse{}, 0, nil
	}

	ctx, cancel := context.WithTimeout(ctx, s.limits.Timeout)
	defer cancel()

	cityNames := make(map[int64]string, len(cities))
	cityIDs := make([]int64, 0, len(cities))
	for _, city := range cities {
		cityNames[city.ID] = city.Name
		cityIDs = append(cityIDs, city.ID)
	}

	hotels, err := s.pricedHotels(ctx, cityIDs, stayDates(checkIn, nights))
	if err != nil {
		return nil, 0, searchError(ctx, fmt.Errorf("search hotels: %w", err))
	}

	hotels = filterByAvgPrice(hotels, minPrice, maxPrice)
	sortByAvgPrice(hotels, query.Sort == models.SortPriceDesc)

	total := int64(len(hotels))
	page := paginate(hotels, query.Page, query.Limit)

	responses := make([]models.HotelSearchResponse, 0, len(page))
	for _, hotel := range page {
		responses = append(responses, models.HotelSearchResponse{
			ID:   hotel.ID,
			Name: hotel.Name,
			City: models.HotelCityResponse{
				ID:   hotel.CityID,
				Name: cityNames[hotel.CityID],
			},
			Nights:          nights,
			AvgNightlyPrice: decimal.New(hotel.AvgPrice, -2),
			TotalPrice:      decimal.New(hotel.Total, -2),
		})
	}

	return responses, total, nil
}

// pricedHotels returns, unordered, every hotel priced on all of the dates.
func (s *SearchService) pricedHotels(ctx context.Context, cityIDs []int64, dates []string) ([]pricedHotel, error) {
	nightPrices, err := s.nightPrices(ctx, cityIDs, dates)
	if err != nil {
		return nil, err
	}

	nights := int64(len(dates))
	var hotels []pricedHotel
	for _, cityID := range cityIDs {
		cityNights := make([][]models.NightPrice, len(dates))
		for i, date := range dates {
			cityNights[i] = nightPrices[cache.NightKey{CityID: cityID, Date: date}]
		}

		for _, stay := range stayTotals(cityNights) {
			// Deleted, or created since the last refresh.
			name, ok := s.hotels.Name(stay.HotelID)
			if !ok {
				continue
			}
			hotels = append(hotels, pricedHotel{
				ID:       stay.HotelID,
				Name:     name,
				CityID:   cityID,
				Total:    stay.Price,
				AvgPrice: roundDiv(stay.Price, nights),
			})
		}
	}

	return hotels, nil
}

// nightPrices reads from the cache, falling back to Postgres for missing
// nights or when Redis fails.
func (s *SearchService) nightPrices(ctx context.Context, cityIDs []int64, dates []string) (map[cache.NightKey][]models.NightPrice, error) {
	keys := make([]cache.NightKey, 0, len(cityIDs)*len(dates))
	for _, cityID := range cityIDs {
		for _, date := range dates {
			keys = append(keys, cache.NightKey{CityID: cityID, Date: date})
		}
	}

	entries, found, err := s.prices.GetMany(ctx, keys)
	if err != nil {
		log.Printf("get night price cache failed: %v", err)
		found = make([]bool, len(keys))
	}

	result := make(map[cache.NightKey][]models.NightPrice, len(keys))
	var missingCities []int64
	var missingDates []string
	for i, key := range keys {
		if found[i] {
			result[key] = entries[i]
			continue
		}
		if !slices.Contains(missingCities, key.CityID) {
			missingCities = append(missingCities, key.CityID)
		}
		if !slices.Contains(missingDates, key.Date) {
			missingDates = append(missingDates, key.Date)
		}
	}
	if len(missingCities) == 0 {
		return result, nil
	}

	fetched, err := s.fetchNightPrices(ctx, missingCities, missingDates)
	if err != nil {
		return nil, err
	}
	for key, prices := range fetched {
		result[key] = prices
	}

	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), nightPriceCacheWriteTimeout)
	defer cancel()
	if err := s.prices.SetMany(writeCtx, fetched, nightPriceCacheTTL, emptyNightPriceCacheTTL); err != nil {
		log.Printf("put night price cache failed: %v", err)
	}

	return result, nil
}

// fetchNightPrices returns an entry, sorted by hotel id, for every city and
// date pair, including empty ones.
func (s *SearchService) fetchNightPrices(ctx context.Context, cityIDs []int64, dates []string) (map[cache.NightKey][]models.NightPrice, error) {
	release, err := s.acquireDBSlot(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.hotelRepo.NightPrices(ctx, cityIDs, dates)
	release()
	if err != nil {
		return nil, err
	}

	fetched := make(map[cache.NightKey][]models.NightPrice, len(cityIDs)*len(dates))
	for _, cityID := range cityIDs {
		for _, date := range dates {
			fetched[cache.NightKey{CityID: cityID, Date: date}] = []models.NightPrice{}
		}
	}
	for _, row := range rows {
		key := cache.NightKey{CityID: row.CityID, Date: row.StayDate}
		fetched[key] = append(fetched[key], models.NightPrice{HotelID: row.HotelID, Price: row.Price})
	}
	for _, prices := range fetched {
		slices.SortFunc(prices, func(a, b models.NightPrice) int { return cmp.Compare(a.HotelID, b.HotelID) })
	}

	return fetched, nil
}

// acquireDBSlot waits up to QueueTimeout for a query slot, then gives up
// with a 503.
func (s *SearchService) acquireDBSlot(ctx context.Context) (release func(), err error) {
	timer := time.NewTimer(s.limits.QueueTimeout)
	defer timer.Stop()

	select {
	case s.dbSlots <- struct{}{}:
		return func() { <-s.dbSlots }, nil
	case <-timer.C:
		return nil, apperror.Timeout("search is busy, please try again")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func searchError(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return apperror.Timeout("search took too long, please try again").Wrap(err)
	}
	return err
}

func stayDates(checkIn time.Time, nights int) []string {
	dates := make([]string, nights)
	for i := range dates {
		dates[i] = checkIn.AddDate(0, 0, i).Format(models.DateLayout)
	}
	return dates
}

// stayTotals sums the hotels priced on every night. Each night must be sorted
// by hotel id.
func stayTotals(nights [][]models.NightPrice) []models.NightPrice {
	if len(nights) == 0 {
		return nil
	}

	totals := slices.Clone(nights[0])
	for _, night := range nights[1:] {
		kept := totals[:0]
		j := 0
		for _, stay := range totals {
			for j < len(night) && night[j].HotelID < stay.HotelID {
				j++
			}
			if j < len(night) && night[j].HotelID == stay.HotelID {
				stay.Price += night[j].Price
				kept = append(kept, stay)
				j++
			}
		}
		totals = kept
	}
	return totals
}

// roundDiv divides rounding half up, like Postgres's ROUND.
func roundDiv(total, n int64) int64 {
	return (2*total + n) / (2 * n)
}

func filterByAvgPrice(hotels []pricedHotel, minPrice, maxPrice *decimal.Decimal) []pricedHotel {
	if minPrice == nil && maxPrice == nil {
		return hotels
	}

	lo, hi := int64(0), int64(math.MaxInt64)
	if minPrice != nil {
		lo = toMinorUnits(minPrice.Shift(2).Ceil())
	}
	if maxPrice != nil {
		hi = toMinorUnits(maxPrice.Shift(2).Floor())
	}

	filtered := make([]pricedHotel, 0, len(hotels))
	for _, hotel := range hotels {
		if hotel.AvgPrice >= lo && hotel.AvgPrice <= hi {
			filtered = append(filtered, hotel)
		}
	}
	return filtered
}

// toMinorUnits caps values that don't fit in an int64.
func toMinorUnits(d decimal.Decimal) int64 {
	if d.GreaterThanOrEqual(decimal.NewFromInt(math.MaxInt64)) {
		return math.MaxInt64
	}
	return d.IntPart()
}

// sortByAvgPrice breaks ties by id ascending.
func sortByAvgPrice(hotels []pricedHotel, desc bool) {
	slices.SortFunc(hotels, func(a, b pricedHotel) int {
		c := cmp.Compare(a.AvgPrice, b.AvgPrice)
		if desc {
			c = -c
		}
		if c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
}

func paginate(hotels []pricedHotel, page, limit int) []pricedHotel {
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
