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

// NightPrice is one hotel's price for one night, in minor units (cents).
type NightPrice struct {
	HotelID int64
	Price   int64
}

type CityNightPrice struct {
	CityID   int64  `db:"city_id"`
	HotelID  int64  `db:"hotel_id"`
	StayDate string `db:"stay_date"`
	Price    int64  `db:"price"`
}

type HotelSearchResponse struct {
	ID              int64             `json:"id"`
	Name            string            `json:"name"`
	City            HotelCityResponse `json:"city"`
	Nights          int               `json:"nights"`
	AvgNightlyPrice decimal.Decimal   `json:"avg_nightly_price"`
	TotalPrice      decimal.Decimal   `json:"total_price"`
}
