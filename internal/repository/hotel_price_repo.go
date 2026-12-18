package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"rrtxt/go-hotel-api/internal/apperror"
	"rrtxt/go-hotel-api/internal/models"

	"github.com/guregu/null/v5"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

type HotelPriceRepo struct {
	db *sqlx.DB
}

func NewHotelPriceRepo(db *sqlx.DB) HotelPriceRepo {
	return HotelPriceRepo{db: db}
}

// FindByDateRange returns a live hotel's prices, or not found when the hotel is
// missing or deleted. The hotel check shares the query: a live hotel with no
// prices in range comes back as one row without a stay date.
func (r *HotelPriceRepo) FindByDateRange(ctx context.Context, hotelID int64, from, to string) ([]models.HotelDailyPrice, error) {
	query := `
	SELECT
		h.id AS hotel_id,
		p.stay_date,
		p.price,
		p.created_at,
		p.updated_at
	FROM hotels h
	LEFT JOIN hotel_daily_prices p
		ON p.hotel_id = h.id
		AND p.stay_date BETWEEN $2::date AND $3::date
	WHERE h.id = $1
		AND h.deleted_at IS NULL
	ORDER BY p.stay_date
	`

	var rows []struct {
		HotelID   int64               `db:"hotel_id"`
		StayDate  *time.Time          `db:"stay_date"`
		Price     decimal.NullDecimal `db:"price"`
		CreatedAt *time.Time          `db:"created_at"`
		UpdatedAt null.Time           `db:"updated_at"`
	}
	err := r.db.SelectContext(ctx, &rows, query, hotelID, from, to)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, apperror.NotFound("hotel not found")
	}

	prices := make([]models.HotelDailyPrice, 0, len(rows))
	for _, row := range rows {
		if row.StayDate == nil {
			continue
		}
		prices = append(prices, models.HotelDailyPrice{
			HotelID:   row.HotelID,
			StayDate:  *row.StayDate,
			Price:     row.Price.Decimal,
			CreatedAt: *row.CreatedAt,
			UpdatedAt: row.UpdatedAt,
		})
	}

	return prices, nil
}

func (r *HotelPriceRepo) FindByDate(ctx context.Context, hotelID int64, date string) (models.HotelDailyPrice, error) {
	query := `
	SELECT
		hotel_id,
		stay_date,
		price,
		created_at,
		updated_at
	FROM hotel_daily_prices
	WHERE hotel_id = $1
		AND stay_date = $2::date
	`

	var price models.HotelDailyPrice
	err := r.db.GetContext(ctx, &price, query, hotelID, date)
	if errors.Is(err, sql.ErrNoRows) {
		return price, apperror.NotFound("price not found").Wrap(err)
	}
	if err != nil {
		return price, err
	}

	return price, nil
}

func (r *HotelPriceRepo) Upsert(ctx context.Context, hotelID int64, date string, price decimal.Decimal) (models.HotelDailyPrice, error) {
	query := `
	INSERT INTO hotel_daily_prices (hotel_id, stay_date, price)
	VALUES ($1, $2::date, $3)
	ON CONFLICT (hotel_id, stay_date)
	DO UPDATE SET
		price = EXCLUDED.price,
		updated_at = NOW()
	RETURNING
		hotel_id,
		stay_date,
		price,
		created_at,
		updated_at
	`

	var result models.HotelDailyPrice
	err := r.db.GetContext(ctx, &result, query, hotelID, date, price)
	if err != nil {
		return result, mapHotelPriceWriteError(err)
	}

	return result, nil
}

func (r *HotelPriceRepo) UpsertRange(ctx context.Context, hotelID int64, from, to string, price decimal.Decimal) ([]models.HotelDailyPrice, error) {
	query := `
	WITH upserted AS (
		INSERT INTO hotel_daily_prices (hotel_id, stay_date, price)
		SELECT $1, d::date, $4
		FROM generate_series($2::date, $3::date, INTERVAL '1 day') AS d
		ON CONFLICT (hotel_id, stay_date)
		DO UPDATE SET
			price = EXCLUDED.price,
			updated_at = NOW()
		RETURNING
			hotel_id,
			stay_date,
			price,
			created_at,
			updated_at
	)
	SELECT *
	FROM upserted
	ORDER BY stay_date
	`

	var prices []models.HotelDailyPrice
	err := r.db.SelectContext(ctx, &prices, query, hotelID, from, to, price)
	if err != nil {
		return nil, mapHotelPriceWriteError(err)
	}

	return prices, nil
}

func (r *HotelPriceRepo) Delete(ctx context.Context, hotelID int64, date string) error {
	query := `
	DELETE FROM hotel_daily_prices
	WHERE hotel_id = $1
		AND stay_date = $2::date
	`

	result, err := r.db.ExecContext(ctx, query, hotelID, date)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return apperror.NotFound("price not found")
	}

	return nil
}

func mapHotelPriceWriteError(err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == pqForeignKeyViolation {
		return apperror.NotFound("hotel not found").Wrap(err)
	}

	return err
}
