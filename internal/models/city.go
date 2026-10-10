package models

import (
	"time"

	"github.com/guregu/null/v5"
)

type City struct {
	ID        int64     `db:"id"`
	Name      string    `db:"name"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt null.Time `db:"updated_at"`
	DeletedAt null.Time `db:"deleted_at"`
}

func (c City) Response() CityResponse {
	return CityResponse{
		ID:        c.ID,
		Name:      c.Name,
		CreatedAt: c.CreatedAt,
		UpdatedAt: c.UpdatedAt,
	}
}

type CityResponse struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt null.Time `json:"updated_at"`
}

type CityIDParam struct {
	ID int64 `uri:"id" binding:"gt=0"`
}

type CreateCityRequest struct {
	Name string `json:"name" binding:"required,max=255"`
}

type UpdateCityRequest struct {
	Name string `json:"name" binding:"required,max=255"`
}
