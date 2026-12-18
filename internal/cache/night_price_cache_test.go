package cache

import (
	"errors"
	"slices"
	"testing"
	"time"

	"rrtxt/go-hotel-api/internal/models"
)

func TestNightPricesRoundTrip(t *testing.T) {
	tests := []struct {
		name   string
		prices []models.NightPrice
	}{
		{"empty", []models.NightPrice{}},
		{"one", []models.NightPrice{{HotelID: 1, Price: 0}}},
		{"dense and sparse ids", []models.NightPrice{
			{HotelID: 7, Price: 45_000_000},
			{HotelID: 8, Price: 123},
			{HotelID: 70_000, Price: 999_999_999_999},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodeNightPrices(encodeNightPrices(tt.prices))
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if !slices.Equal(got, tt.prices) {
				t.Errorf("round trip = %v, want %v", got, tt.prices)
			}
		})
	}
}

func TestDecodeNightPricesRejectsTruncatedEntry(t *testing.T) {
	data := encodeNightPrices([]models.NightPrice{{HotelID: 1, Price: 500_000_00}})

	_, err := decodeNightPrices(data[:len(data)-1])
	if !errors.Is(err, errCorruptEntry) {
		t.Errorf("err = %v, want errCorruptEntry", err)
	}
}

func TestJitterStaysWithinTwentyPercent(t *testing.T) {
	const ttl = 5 * time.Minute
	minTTL, maxTTL := ttl*4/5, ttl*6/5

	seen := map[time.Duration]bool{}
	for range 1000 {
		got := jitter(ttl)
		if got < minTTL || got > maxTTL {
			t.Fatalf("jitter(%v) = %v, want within [%v, %v]", ttl, got, minTTL, maxTTL)
		}
		seen[got] = true
	}
	if len(seen) < 2 {
		t.Errorf("jitter(%v) returned the same value 1000 times", ttl)
	}
}
