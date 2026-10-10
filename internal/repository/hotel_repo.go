package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"rrtxt/go-hotel-api/internal/apperror"
	"rrtxt/go-hotel-api/internal/models"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

const pqForeignKeyViolation = "23503"

type HotelRepo struct {
	db *sqlx.DB
}

func NewHotelRepo(db *sqlx.DB) HotelRepo {
	return HotelRepo{db: db}
}

func (r *HotelRepo) FindAll(ctx context.Context, filter models.HotelFilter) ([]models.Hotel, int64, error) {
	conditions := []string{"h.deleted_at IS NULL"}
	args := []any{}

	if filter.CityID > 0 {
		args = append(args, filter.CityID)
		conditions = append(conditions, fmt.Sprintf("h.city_id = $%d", len(args)))
	}

	where := "WHERE " + strings.Join(conditions, " AND ")

	countQuery := `
	SELECT COUNT(*)
	FROM hotels h
	` + where

	var total int64
	err := r.db.GetContext(ctx, &total, countQuery, args...)
	if err != nil {
		return nil, 0, err
	}

	args = append(args, filter.Limit, filter.Offset)
	query := fmt.Sprintf(`
	SELECT
		h.id,
		h.name,
		h.city_id,
		c.name AS city_name,
		h.created_at,
		h.updated_at
	FROM hotels h
	JOIN cities c ON c.id = h.city_id
	%s
	ORDER BY h.id
	LIMIT $%d OFFSET $%d
	`, where, len(args)-1, len(args))

	var hotels []models.Hotel
	err = r.db.SelectContext(ctx, &hotels, query, args...)
	if err != nil {
		return nil, 0, err
	}

	return hotels, total, nil
}

func (r *HotelRepo) FindByID(ctx context.Context, id int64) (models.Hotel, error) {
	query := `
	SELECT
		h.id,
		h.name,
		h.city_id,
		c.name AS city_name,
		h.created_at,
		h.updated_at
	FROM hotels h
	JOIN cities c ON c.id = h.city_id
	WHERE h.id = $1
		AND h.deleted_at IS NULL
	`

	var hotel models.Hotel
	err := r.db.GetContext(ctx, &hotel, query, id)
	if errors.Is(err, sql.ErrNoRows) {
		return hotel, apperror.NotFound("hotel not found").Wrap(err)
	}
	if err != nil {
		return hotel, err
	}

	return hotel, nil
}

func (r *HotelRepo) Create(ctx context.Context, name string, cityID int64) (models.Hotel, error) {
	query := `
	WITH inserted AS (
		INSERT INTO hotels (name, city_id)
		VALUES ($1, $2)
		RETURNING id, name, city_id, created_at, updated_at
	)
	SELECT
		i.id,
		i.name,
		i.city_id,
		c.name AS city_name,
		i.created_at,
		i.updated_at
	FROM inserted i
	JOIN cities c ON c.id = i.city_id
	`

	var hotel models.Hotel
	err := r.db.GetContext(ctx, &hotel, query, name, cityID)
	if err != nil {
		return hotel, mapHotelWriteError(err)
	}

	return hotel, nil
}

func (r *HotelRepo) BulkCreate(ctx context.Context, hotels []models.NewHotel) ([]models.Hotel, error) {
	if len(hotels) == 0 {
		return []models.Hotel{}, nil
	}

	names := make([]string, 0, len(hotels))
	cityIDs := make([]int64, 0, len(hotels))
	for _, hotel := range hotels {
		names = append(names, hotel.Name)
		cityIDs = append(cityIDs, hotel.CityID)
	}

	query := `
	WITH inserted AS (
		INSERT INTO hotels (name, city_id)
		SELECT *
		FROM unnest($1::text[], $2::bigint[])
		RETURNING id, name, city_id, created_at, updated_at
	)
	SELECT
		i.id,
		i.name,
		i.city_id,
		c.name AS city_name,
		i.created_at,
		i.updated_at
	FROM inserted i
	JOIN cities c ON c.id = i.city_id
	ORDER BY i.id
	`

	var result []models.Hotel
	err := r.db.SelectContext(ctx, &result, query, pq.Array(names), pq.Array(cityIDs))
	if err != nil {
		return nil, mapHotelWriteError(err)
	}

	return result, nil
}

func (r *HotelRepo) Update(ctx context.Context, id int64, name string, cityID int64) (models.Hotel, error) {
	query := `
	WITH updated AS (
		UPDATE hotels
		SET
			name = $1,
			city_id = $2,
			updated_at = NOW()
		WHERE id = $3
			AND deleted_at IS NULL
		RETURNING id, name, city_id, created_at, updated_at
	)
	SELECT
		u.id,
		u.name,
		u.city_id,
		c.name AS city_name,
		u.created_at,
		u.updated_at
	FROM updated u
	JOIN cities c ON c.id = u.city_id
	`

	var hotel models.Hotel
	err := r.db.GetContext(ctx, &hotel, query, name, cityID, id)
	if errors.Is(err, sql.ErrNoRows) {
		return hotel, apperror.NotFound("hotel not found").Wrap(err)
	}
	if err != nil {
		return hotel, mapHotelWriteError(err)
	}

	return hotel, nil
}

func (r *HotelRepo) SoftDelete(ctx context.Context, id int64) error {
	query := `
	UPDATE hotels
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
		return apperror.NotFound("hotel not found")
	}

	return nil
}

func (r *HotelRepo) Search(ctx context.Context, filter models.HotelSearchFilter) ([]models.HotelSearchResult, int64, error) {
	if !filter.SortOrder.IsValid() {
		return nil, 0, fmt.Errorf("invalid sort order %q", filter.SortOrder)
	}

	query := fmt.Sprintf(`
	WITH priced AS (
		SELECT
			h.id,
			h.name,
			c.id AS city_id,
			c.name AS city_name,
			SUM(p.price) AS total_price,
			ROUND(SUM(p.price) / COUNT(*), 2) AS avg_nightly_price
		FROM cities c
		JOIN hotels h
			ON h.city_id = c.id
			AND h.deleted_at IS NULL
		JOIN hotel_daily_prices p
			ON p.hotel_id = h.id
			AND p.stay_date >= $2::date
			AND p.stay_date < $3::date
		WHERE c.deleted_at IS NULL
			AND c.name ILIKE $1
		GROUP BY h.id, c.id
		HAVING COUNT(*) = $4
	)
	SELECT
		id,
		name,
		city_id,
		city_name,
		total_price,
		avg_nightly_price,
		COUNT(*) OVER () AS total_count
	FROM priced
	WHERE ($5::numeric IS NULL OR avg_nightly_price >= $5::numeric)
		AND ($6::numeric IS NULL OR avg_nightly_price <= $6::numeric)
	ORDER BY avg_nightly_price %s, id ASC
	LIMIT $7 OFFSET $8
	`, filter.SortOrder)

	args := []any{
		"%" + escapeLike(filter.Location) + "%",
		filter.CheckIn,
		filter.CheckOut,
		filter.Nights,
		nullableDecimal(filter.MinPrice),
		nullableDecimal(filter.MaxPrice),
		filter.Limit,
		filter.Offset,
	}

	var results []models.HotelSearchResult
	err := r.db.SelectContext(ctx, &results, query, args...)
	if err != nil {
		return nil, 0, err
	}

	var total int64
	if len(results) > 0 {
		total = results[0].TotalCount
	}

	return results, total, nil
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func nullableDecimal(d *decimal.Decimal) any {
	if d == nil {
		return nil
	}
	return *d
}

func mapHotelWriteError(err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == pqForeignKeyViolation {
		return apperror.BadRequest("city not found").Wrap(err)
	}

	return err
}
