package repository

import (
	"context"
	"database/sql"
	"errors"

	"rrtxt/go-hotel-api/internal/apperror"
	"rrtxt/go-hotel-api/internal/models"

	"github.com/jmoiron/sqlx"
)

type CityRepo struct {
	db *sqlx.DB
}

func NewCityRepo(db *sqlx.DB) CityRepo {
	return CityRepo{db: db}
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

func (r *CityRepo) FindByID(ctx context.Context, id int64) (models.City, error) {
	query := `
	SELECT
		id,
		name,
		created_at,
		updated_at
	FROM cities
	WHERE id = $1
	`

	var city models.City
	err := r.db.GetContext(ctx, &city, query, id)
	if errors.Is(err, sql.ErrNoRows) {
		return city, apperror.NotFound("city not found").Wrap(err)
	}
	if err != nil {
		return city, err
	}

	return city, nil
}
