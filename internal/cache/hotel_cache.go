package cache

import (
	"context"
	"sync/atomic"
	"time"

	"rrtxt/go-hotel-api/internal/repository"
)

// HotelCache keeps every live hotel's name in memory, refreshed on an
// interval like CityCache.
type HotelCache struct {
	repo  repository.HotelRepo
	names atomic.Pointer[map[int64]string]
}

func NewHotelCache(repo repository.HotelRepo) *HotelCache {
	return &HotelCache{repo: repo}
}

// Load replaces the snapshot with the hotels currently in the database.
func (c *HotelCache) Load(ctx context.Context) error {
	hotels, err := c.repo.FindAllNames(ctx)
	if err != nil {
		return err
	}

	names := make(map[int64]string, len(hotels))
	for _, hotel := range hotels {
		names[hotel.ID] = hotel.Name
	}
	c.names.Store(&names)

	return nil
}

// Refresh reloads the snapshot every interval until ctx is done.
func (c *HotelCache) Refresh(ctx context.Context, interval time.Duration) {
	refreshEvery(ctx, interval, "hotel", c.Load)
}

func (c *HotelCache) Name(id int64) (string, bool) {
	names := c.names.Load()
	if names == nil {
		return "", false
	}
	name, ok := (*names)[id]
	return name, ok
}
