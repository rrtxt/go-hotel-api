package models

import "github.com/shopspring/decimal"

const (
	SortPriceAsc  = "price_asc"
	SortPriceDesc = "price_desc"
)

type SearchHotelsQuery struct {
	Location string `form:"location" binding:"required,max=100"`
	CheckIn  string `form:"check_in" binding:"required,datetime=2006-01-02"`
	CheckOut string `form:"check_out" binding:"required,datetime=2006-01-02"`
	MinPrice string `form:"min_price"`
	MaxPrice string `form:"max_price"`
	Sort     string `form:"sort,default=price_asc" binding:"oneof=price_asc price_desc"`
	Page     int    `form:"page,default=1" binding:"gte=1"`
	Limit    int    `form:"limit,default=20" binding:"gte=1,lte=100"`
}

type HotelSearchFilter struct {
	CityIDs  []int64
	CheckIn  string
	CheckOut string
	Nights   int
}

// HotelSearchResult is one priced hotel. A cached search stores every hotel in
// its cities, so the JSON keys are kept short to keep cache entries small.
type HotelSearchResult struct {
	ID              int64           `db:"id" json:"i"`
	Name            string          `db:"name" json:"n"`
	CityID          int64           `db:"city_id" json:"c"`
	TotalPrice      decimal.Decimal `db:"total_price" json:"t"`
	AvgNightlyPrice decimal.Decimal `db:"avg_nightly_price" json:"a"`
}

func (r HotelSearchResult) Response(nights int, cityName string) HotelSearchResponse {
	return HotelSearchResponse{
		ID:   r.ID,
		Name: r.Name,
		City: HotelCityResponse{
			ID:   r.CityID,
			Name: cityName,
		},
		Nights:          nights,
		AvgNightlyPrice: r.AvgNightlyPrice,
		TotalPrice:      r.TotalPrice,
	}
}

type HotelSearchResponse struct {
	ID              int64             `json:"id"`
	Name            string            `json:"name"`
	City            HotelCityResponse `json:"city"`
	Nights          int               `json:"nights"`
	AvgNightlyPrice decimal.Decimal   `json:"avg_nightly_price"`
	TotalPrice      decimal.Decimal   `json:"total_price"`
}
