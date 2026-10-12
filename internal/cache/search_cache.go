package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"rrtxt/go-hotel-api/internal/models"

	"github.com/redis/go-redis/v9"
)

type SearchCache struct {
	client *redis.Client
}

func NewSearchCache(client *redis.Client) SearchCache {
	return SearchCache{client: client}
}

type HotelSearchResultCache struct {
	Results []models.HotelSearchResult `json:"results"`
	Count   int64                      `json:"count"`
}

func (c *SearchCache) Set(ctx context.Context, param models.SearchHotelsQuery, results []models.HotelSearchResult, count int64, exp_duration time.Duration) error {
	key, err := c.generateKey(param)
	if err != nil {
		return fmt.Errorf("generating key: %w", err)
	}

	data := HotelSearchResultCache{
		Results: results,
		Count:   count,
	}

	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("convert data into json: %w", err)
	}

	err = c.client.Set(ctx, key, jsonData, exp_duration).Err()
	if err != nil {
		return fmt.Errorf("set cache: %w", err)
	}
	return nil
}

func (c *SearchCache) Get(ctx context.Context, param models.SearchHotelsQuery) (*HotelSearchResultCache, error) {
	var result HotelSearchResultCache

	key, err := c.generateKey(param)
	if err != nil {
		return nil, fmt.Errorf("generating key: %w", err)
	}

	data, err := c.client.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			return nil, nil
		}
		return nil, fmt.Errorf("get cache: %w", err)
	}

	err = json.Unmarshal([]byte(data), &result)
	if err != nil {
		return nil, fmt.Errorf("unmarshaling data: %w", err)
	}

	return &result, nil
}

func (c *SearchCache) generateKey(p models.SearchHotelsQuery) (string, error) {
	p.Location = strings.ToLower(strings.TrimSpace(p.Location))

	data, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("convert query into json: %w", err)
	}

	hash := sha256.Sum256(data)
	key := "hotel:search:" + hex.EncodeToString(hash[:])
	return key, nil
}
