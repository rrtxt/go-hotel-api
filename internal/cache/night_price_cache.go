package cache

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"strconv"
	"time"

	"rrtxt/go-hotel-api/internal/models"

	"github.com/redis/go-redis/v9"
)

// Bump the version whenever the key or value changes shape.
const nightPriceKeyPrefix = "hotel:night-prices:v1:"

// NightPriceCache stores every hotel's price per city and night, so
// overlapping stays share entries.
type NightPriceCache struct {
	client *redis.Client
}

func NewNightPriceCache(client *redis.Client) NightPriceCache {
	return NightPriceCache{client: client}
}

type NightKey struct {
	CityID int64
	Date   string
}

func (k NightKey) String() string {
	return nightPriceKeyPrefix + strconv.FormatInt(k.CityID, 10) + ":" + k.Date
}

// GetMany looks up every key in one round trip. A found but empty entry means
// the city has no priced hotels that night.
func (c *NightPriceCache) GetMany(ctx context.Context, keys []NightKey) (entries [][]models.NightPrice, found []bool, err error) {
	names := make([]string, len(keys))
	for i, key := range keys {
		names[i] = key.String()
	}

	values, err := c.client.MGet(ctx, names...).Result()
	if err != nil {
		return nil, nil, fmt.Errorf("get cache: %w", err)
	}

	entries = make([][]models.NightPrice, len(keys))
	found = make([]bool, len(keys))
	for i, value := range values {
		data, ok := value.(string)
		if !ok {
			continue
		}

		prices, err := decodeNightPrices([]byte(data))
		if err != nil {
			return nil, nil, fmt.Errorf("decode %s: %w", names[i], err)
		}
		entries[i] = prices
		found[i] = true
	}

	return entries, found, nil
}

// SetMany stores every entry in one round trip. Empty entries get emptyTTL.
func (c *NightPriceCache) SetMany(ctx context.Context, entries map[NightKey][]models.NightPrice, ttl, emptyTTL time.Duration) error {
	pipe := c.client.Pipeline()
	for key, prices := range entries {
		entryTTL := ttl
		if len(prices) == 0 {
			entryTTL = emptyTTL
		}
		pipe.Set(ctx, key.String(), encodeNightPrices(prices), jitter(entryTTL))
	}

	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("set cache: %w", err)
	}
	return nil
}

// jitter spreads ttl by ±20%, so entries written together don't all expire
// together and send their refills to Postgres at once.
func jitter(ttl time.Duration) time.Duration {
	spread := ttl / 5
	if spread <= 0 {
		return ttl
	}
	return ttl - spread + rand.N(2*spread+1)
}

// encodeNightPrices packs prices, sorted by hotel id, as varint pairs of
// hotel id gap and price.
func encodeNightPrices(prices []models.NightPrice) []byte {
	buf := make([]byte, 0, len(prices)*6)
	var prevID int64
	for _, p := range prices {
		buf = binary.AppendUvarint(buf, uint64(p.HotelID-prevID))
		buf = binary.AppendVarint(buf, p.Price)
		prevID = p.HotelID
	}
	return buf
}

var errCorruptEntry = errors.New("corrupt night price entry")

func decodeNightPrices(data []byte) ([]models.NightPrice, error) {
	prices := make([]models.NightPrice, 0, len(data)/4)
	var id int64
	for len(data) > 0 {
		gap, n := binary.Uvarint(data)
		if n <= 0 {
			return nil, errCorruptEntry
		}
		data = data[n:]

		price, n := binary.Varint(data)
		if n <= 0 {
			return nil, errCorruptEntry
		}
		data = data[n:]

		id += int64(gap)
		prices = append(prices, models.NightPrice{HotelID: id, Price: price})
	}
	return prices, nil
}
