package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"rrtxt/go-hotel-api/internal/models"

	"github.com/redis/go-redis/v9"
)

// v2: keyed by city ids and dates, holding every priced hotel. Bump the version
// whenever the key or the stored value changes shape.
const searchKeyPrefix = "hotel:search:v2:"

type SearchCache struct {
	client *redis.Client
}

func NewSearchCache(client *redis.Client) SearchCache {
	return SearchCache{client: client}
}

// SearchKey identifies one cached result set. Sort, price filters and paging
// are applied after the lookup, so they are not part of the key.
type SearchKey struct {
	CityIDs  []int64
	CheckIn  string
	CheckOut string
}

// String gives "hotel:search:v2:<check_in>:<check_out>:<hash of city ids>".
// The ids are sorted first, so any location text that matches the same cities
// shares one key. They are hashed to keep the key short for broad keywords.
func (k SearchKey) String() string {
	ids := slices.Clone(k.CityIDs)
	slices.Sort(ids)

	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}

	hash := sha256.Sum256([]byte(strings.Join(parts, ",")))
	return searchKeyPrefix + k.CheckIn + ":" + k.CheckOut + ":" + hex.EncodeToString(hash[:8])
}

// Get returns the cached hotels and true on a hit, or false on a miss.
func (c *SearchCache) Get(ctx context.Context, key SearchKey) ([]models.HotelSearchResult, bool, error) {
	data, err := c.client.Get(ctx, key.String()).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("get cache: %w", err)
	}

	var results []models.HotelSearchResult
	if err := json.Unmarshal(data, &results); err != nil {
		return nil, false, fmt.Errorf("unmarshaling data: %w", err)
	}

	return results, true, nil
}

func (c *SearchCache) Set(ctx context.Context, key SearchKey, results []models.HotelSearchResult, ttl time.Duration) error {
	data, err := json.Marshal(results)
	if err != nil {
		return fmt.Errorf("convert data into json: %w", err)
	}

	if err := c.client.Set(ctx, key.String(), data, ttl).Err(); err != nil {
		return fmt.Errorf("set cache: %w", err)
	}
	return nil
}
