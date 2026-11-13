package repository

import (
	"context"
	"database/sql"
	"errors"

	"rrtxt/go-hotel-api/internal/apperror"
	"rrtxt/go-hotel-api/internal/models"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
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
	WHERE deleted_at IS NULL
	`

	var cities []models.City
	err := r.db.SelectContext(ctx, &cities, query)
	if err != nil {
		return cities, err
	}

	return cities, nil
}

// FindAllByNameLike returns the live cities whose name contains keyword,
// ignoring case, ordered by id.
func (r *CityRepo) FindAllByNameLike(ctx context.Context, keyword string) ([]models.City, error) {
	query := `
	SELECT
		id,
		name,
		created_at,
		updated_at
	FROM cities
	WHERE deleted_at IS NULL
		AND name ILIKE $1
	ORDER BY id
	`

	var cities []models.City
	err := r.db.SelectContext(ctx, &cities, query, "%"+escapeLike(keyword)+"%")
	if err != nil {
		return nil, err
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
		AND deleted_at IS NULL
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

func (r *CityRepo) Create(ctx context.Context, name string) (models.City, error) {
	query := `
	INSERT INTO cities (name)
	VALUES ($1)
	RETURNING
		id,
		name,
		created_at,
		updated_at
	`

	var city models.City
	err := r.db.GetContext(ctx, &city, query, name)
	if err != nil {
		return city, err
	}

	return city, nil
}

func (r *CityRepo) BulkCreate(ctx context.Context, names []string) ([]models.City, error) {
	if len(names) == 0 {
		return []models.City{}, nil
	}

	query := `
	WITH inserted AS (
		INSERT INTO cities (name)
		SELECT unnest($1::text[])
		RETURNING
			id,
			name,
			created_at,
			updated_at
	)
	SELECT *
	FROM inserted
	ORDER BY id
	`

	var cities []models.City
	err := r.db.SelectContext(ctx, &cities, query, pq.Array(names))
	if err != nil {
		return nil, err
	}

	return cities, nil
}

func (r *CityRepo) Update(ctx context.Context, id int64, name string) (models.City, error) {
	query := `
	UPDATE cities
	SET
		name = $1,
		updated_at = NOW()
	WHERE id = $2
		AND deleted_at IS NULL
	RETURNING
		id,
		name,
		created_at,
		updated_at
	`

	var city models.City
	err := r.db.GetContext(ctx, &city, query, name, id)
	if errors.Is(err, sql.ErrNoRows) {
		return city, apperror.NotFound("city not found").Wrap(err)
	}
	if err != nil {
		return city, err
	}

	return city, nil
}

func (r *CityRepo) SoftDelete(ctx context.Context, id int64) error {
	query := `
	UPDATE cities
	SET deleted_at = NOW()
	WHERE id = $1
		AND deleted_at IS NULL
	`

	result, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return apperror.NotFound("city not found")
	}

	return nil
}

func (r *CityRepo) HasActiveHotels(ctx context.Context, id int64) (bool, error) {
	query := `
	SELECT EXISTS (
		SELECT 1
		FROM hotels
		WHERE city_id = $1
			AND deleted_at IS NULL
	)
	`

	var exists bool
	err := r.db.GetContext(ctx, &exists, query, id)
	if err != nil {
		return false, err
	}

	return exists, nil
}
