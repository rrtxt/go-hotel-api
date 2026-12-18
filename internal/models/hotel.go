package models

import (
	"time"

	"github.com/guregu/null/v5"
)

type Hotel struct {
	ID        int64     `db:"id"`
	Name      string    `db:"name"`
	CityID    int64     `db:"city_id"`
	CityName  string    `db:"city_name"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt null.Time `db:"updated_at"`
	DeletedAt null.Time `db:"deleted_at"`
}

func (h Hotel) Response() HotelResponse {
	return HotelResponse{
		ID:   h.ID,
		Name: h.Name,
		City: HotelCityResponse{
			ID:   h.CityID,
			Name: h.CityName,
		},
		CreatedAt: h.CreatedAt,
		UpdatedAt: h.UpdatedAt,
	}
}

type HotelResponse struct {
	ID        int64             `json:"id"`
	Name      string            `json:"name"`
	City      HotelCityResponse `json:"city"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt null.Time         `json:"updated_at"`
}

type HotelCityResponse struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type HotelName struct {
	ID   int64  `db:"id"`
	Name string `db:"name"`
}

type NewHotel struct {
	Name   string
	CityID int64
}

type HotelIDParam struct {
	ID int64 `uri:"id" binding:"gt=0"`
}

type ListHotelsQuery struct {
	CityID int64 `form:"city_id" binding:"omitempty,gt=0"`
	Page   int   `form:"page,default=1" binding:"gte=1"`
	Limit  int   `form:"limit,default=20" binding:"gte=1,lte=100"`
}

type HotelFilter struct {
	CityID int64
	Limit  int
	Offset int
}

type CreateHotelRequest struct {
	Name   string `json:"name" binding:"required,max=255"`
	CityID int64  `json:"city_id" binding:"required,gt=0"`
}

type UpdateHotelRequest struct {
	Name   string `json:"name" binding:"required,max=255"`
	CityID int64  `json:"city_id" binding:"required,gt=0"`
}
