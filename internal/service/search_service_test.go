package service

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"rrtxt/go-hotel-api/internal/apperror"
	"rrtxt/go-hotel-api/internal/cache"
	"rrtxt/go-hotel-api/internal/models"
	"rrtxt/go-hotel-api/internal/repository"

	"github.com/shopspring/decimal"
)

func TestStayTotals(t *testing.T) {
	nights := [][]models.NightPrice{
		{{HotelID: 1, Price: 100}, {HotelID: 2, Price: 200}, {HotelID: 4, Price: 400}},
		{{HotelID: 1, Price: 110}, {HotelID: 3, Price: 300}, {HotelID: 4, Price: 410}},
		{{HotelID: 1, Price: 120}, {HotelID: 2, Price: 220}, {HotelID: 4, Price: 420}},
	}
	firstNight := slices.Clone(nights[0])

	got := stayTotals(nights)

	// Hotels 2 and 3 miss a night, like HAVING COUNT(*) = nights.
	want := []models.NightPrice{{HotelID: 1, Price: 330}, {HotelID: 4, Price: 1230}}
	if !slices.Equal(got, want) {
		t.Errorf("stayTotals = %v, want %v", got, want)
	}
	if !slices.Equal(nights[0], firstNight) {
		t.Errorf("stayTotals modified its input: %v", nights[0])
	}
}

func TestStayTotalsEmptyNight(t *testing.T) {
	nights := [][]models.NightPrice{{{HotelID: 1, Price: 100}}, {}}

	if got := stayTotals(nights); len(got) != 0 {
		t.Errorf("stayTotals = %v, want none", got)
	}
}

func TestRoundDivMatchesPostgresRound(t *testing.T) {
	for _, tt := range []struct{ total, nights int64 }{
		{100, 3}, {200, 3}, {101, 2}, {1, 2}, {0, 4}, {99_999, 7}, {45_000_000, 1},
	} {
		// ROUND(SUM(price) / COUNT(*), 2) on prices in whole units.
		want := decimal.New(tt.total, -2).DivRound(decimal.NewFromInt(tt.nights), 2)
		got := decimal.New(roundDiv(tt.total, tt.nights), -2)
		if !got.Equal(want) {
			t.Errorf("roundDiv(%d, %d) = %s, want %s", tt.total, tt.nights, got, want)
		}
	}
}

func TestFilterByAvgPrice(t *testing.T) {
	hotels := []pricedHotel{{ID: 1, AvgPrice: 49_999}, {ID: 2, AvgPrice: 50_000}, {ID: 3, AvgPrice: 50_001}}
	price := func(s string) *decimal.Decimal {
		d := decimal.RequireFromString(s)
		return &d
	}

	tests := []struct {
		name     string
		min, max *decimal.Decimal
		want     []int64
	}{
		{"no filter", nil, nil, []int64{1, 2, 3}},
		{"inclusive bounds", price("500"), price("500"), []int64{2}},
		{"fractional min rounds up", price("499.995"), nil, []int64{2, 3}},
		{"fractional max rounds down", nil, price("500.009"), []int64{1, 2}},
		{"huge max", nil, price("1e30"), []int64{1, 2, 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []int64
			for _, h := range filterByAvgPrice(hotels, tt.min, tt.max) {
				got = append(got, h.ID)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("ids = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSortByAvgPriceKeepsTiesInIDOrder(t *testing.T) {
	hotels := []pricedHotel{{ID: 3, AvgPrice: 200}, {ID: 2, AvgPrice: 100}, {ID: 1, AvgPrice: 200}, {ID: 4, AvgPrice: 100}}
	ids := func() []int64 {
		var out []int64
		for _, h := range hotels {
			out = append(out, h.ID)
		}
		return out
	}

	sortByAvgPrice(hotels, false)
	if got, want := ids(), []int64{2, 4, 1, 3}; !slices.Equal(got, want) {
		t.Errorf("asc = %v, want %v", got, want)
	}

	sortByAvgPrice(hotels, true)
	if got, want := ids(), []int64{1, 3, 2, 4}; !slices.Equal(got, want) {
		t.Errorf("desc = %v, want %v", got, want)
	}
}

func TestAcquireDBSlotTurnsAwayWhenFull(t *testing.T) {
	s := NewSearchService(repository.HotelRepo{}, nil, nil, cache.NightPriceCache{}, SearchLimits{
		Timeout:      time.Second,
		MaxDBQueries: 1,
		QueueTimeout: 10 * time.Millisecond,
	})

	release, err := s.acquireDBSlot(context.Background())
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}

	_, err = s.acquireDBSlot(context.Background())
	if !errors.Is(err, apperror.ErrTimeout) {
		t.Fatalf("second acquire err = %v, want a timeout AppError", err)
	}

	release()
	release, err = s.acquireDBSlot(context.Background())
	if err != nil {
		t.Fatalf("acquire after release: %v", err)
	}
	release()
}

func TestStayDates(t *testing.T) {
	checkIn := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)

	got := stayDates(checkIn, 3)

	want := []string{"2026-12-30", "2026-12-31", "2027-01-01"}
	if !slices.Equal(got, want) {
		t.Errorf("stayDates = %v, want %v", got, want)
	}
}
