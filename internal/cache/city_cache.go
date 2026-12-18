package cache

import (
	"cmp"
	"context"
	"log"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"rrtxt/go-hotel-api/internal/models"
	"rrtxt/go-hotel-api/internal/repository"
)

// CityCache keeps every live city in memory, so a search can turn its location
// keyword into city ids without a database round trip. It is refreshed on an
// interval, so a city created, renamed or deleted through the API shows up in
// search only after the next refresh.
type CityCache struct {
	repo     repository.CityRepo
	snapshot atomic.Pointer[[]cachedCity]
}

type cachedCity struct {
	city      models.City
	lowerName string
}

func NewCityCache(repo repository.CityRepo) *CityCache {
	return &CityCache{repo: repo}
}

// Load replaces the snapshot with the cities currently in the database.
func (c *CityCache) Load(ctx context.Context) error {
	cities, err := c.repo.FindAll(ctx)
	if err != nil {
		return err
	}

	slices.SortFunc(cities, func(a, b models.City) int { return cmp.Compare(a.ID, b.ID) })
	snapshot := make([]cachedCity, 0, len(cities))
	for _, city := range cities {
		snapshot = append(snapshot, cachedCity{city: city, lowerName: strings.ToLower(city.Name)})
	}
	c.snapshot.Store(&snapshot)

	return nil
}

// Refresh reloads the snapshot every interval until ctx is done. A failed
// reload is logged and the previous snapshot stays in use.
func (c *CityCache) Refresh(ctx context.Context, interval time.Duration) {
	refreshEvery(ctx, interval, "city", c.Load)
}

func refreshEvery(ctx context.Context, interval time.Duration, name string, load func(context.Context) error) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			loadCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			if err := load(loadCtx); err != nil {
				log.Printf("refresh %s cache failed: %v", name, err)
			}
			cancel()
		}
	}
}

// FindAllByNameLike returns the cities whose name contains keyword, ignoring
// case, ordered by id: the same cities as name ILIKE '%keyword%'.
func (c *CityCache) FindAllByNameLike(keyword string) []models.City {
	snapshot := c.snapshot.Load()
	if snapshot == nil {
		return nil
	}

	keyword = strings.ToLower(keyword)
	var cities []models.City
	for _, cached := range *snapshot {
		if strings.Contains(cached.lowerName, keyword) {
			cities = append(cities, cached.city)
		}
	}
	return cities
}
