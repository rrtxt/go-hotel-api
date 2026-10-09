package repository

import (
	"context"

	"rrtxt/go-hotel-api/internal/models"

	"github.com/jmoiron/sqlx"
)

type CityRepo struct {
	db *sqlx.DB
}

func NewCityRepo(db sqlx.DB) CityRepo {
	return CityRepo{db: &db}
}

func (r *CityRepo) FindAll(ctx context.Context) ([]models.City, error) {
	query := `
	SELECT 
		id,
		name,
		created_at,
		updated_at
	FROM cities
	`

	var cities []models.City
	err := r.db.SelectContext(ctx, &cities, query)
	if err != nil {
		return cities, err
	}

	return cities, nil
}
