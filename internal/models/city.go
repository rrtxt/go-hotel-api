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
}

func (c City) Response() CityResponse {
	return CityResponse(c)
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
