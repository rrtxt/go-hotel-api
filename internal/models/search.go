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
	Location  string           `json:"location"`
	CheckIn   string           `json:"check_in"`
	CheckOut  string           `json:"check_out"`
	Nights    int              `json:"nights"`
	MinPrice  *decimal.Decimal `json:"min_price"`
	MaxPrice  *decimal.Decimal `json:"max_price"`
	SortOrder SortOrder        `json:"sort_order"`
	Limit     int              `json:"limit"`
	Offset    int              `json:"offset"`
}

type HotelSearchResult struct {
	ID              int64           `db:"id"`
	Name            string          `db:"name"`
	CityID          int64           `db:"city_id"`
	CityName        string          `db:"city_name"`
	TotalPrice      decimal.Decimal `db:"total_price"`
	AvgNightlyPrice decimal.Decimal `db:"avg_nightly_price"`
	TotalCount      int64           `db:"total_count"`
}

func (r HotelSearchResult) Response(nights int) HotelSearchResponse {
	return HotelSearchResponse{
		ID:   r.ID,
		Name: r.Name,
		City: HotelCityResponse{
			ID:   r.CityID,
			Name: r.CityName,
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
