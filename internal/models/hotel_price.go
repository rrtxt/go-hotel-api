package models

import (
	"time"

	"github.com/guregu/null/v5"
	"github.com/shopspring/decimal"
)

const DateLayout = "2006-01-02"

type HotelDailyPrice struct {
	ID        int64           `db:"id"`
	HotelID   int64           `db:"hotel_id"`
	StayDate  time.Time       `db:"stay_date"`
	Price     decimal.Decimal `db:"price"`
	CreatedAt time.Time       `db:"created_at"`
	UpdatedAt null.Time       `db:"updated_at"`
}

func (p HotelDailyPrice) Response() HotelDailyPriceResponse {
	return HotelDailyPriceResponse{
		ID:        p.ID,
		HotelID:   p.HotelID,
		StayDate:  p.StayDate.Format(DateLayout),
		Price:     p.Price,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}

type HotelDailyPriceResponse struct {
	ID        int64           `json:"id"`
	HotelID   int64           `json:"hotel_id"`
	StayDate  string          `json:"stay_date"`
	Price     decimal.Decimal `json:"price"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt null.Time       `json:"updated_at"`
}

type HotelPriceDateParam struct {
	ID   int64  `uri:"id" binding:"gt=0"`
	Date string `uri:"date" binding:"datetime=2006-01-02"`
}

type ListHotelPricesQuery struct {
	From string `form:"from" binding:"omitempty,datetime=2006-01-02"`
	To   string `form:"to" binding:"omitempty,datetime=2006-01-02"`
}

type UpsertHotelPriceRequest struct {
	Price *decimal.Decimal `json:"price" binding:"required"`
}

type BulkUpsertHotelPriceRequest struct {
	StartDate string           `json:"start_date" binding:"required,datetime=2006-01-02"`
	EndDate   string           `json:"end_date" binding:"required,datetime=2006-01-02"`
	Price     *decimal.Decimal `json:"price" binding:"required"`
}
