package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"rrtxt/go-hotel-api/internal/config"
	"rrtxt/go-hotel-api/internal/models"

	"github.com/lib/pq"
)

const (
	dropConstraints = `
	ALTER TABLE hotel_daily_prices
		DROP CONSTRAINT IF EXISTS hotel_daily_prices_pkey,
		DROP CONSTRAINT IF EXISTS hotel_daily_prices_hotel_id_fkey
	`
	restorePrimaryKey = `
	ALTER TABLE hotel_daily_prices
		ADD CONSTRAINT hotel_daily_prices_pkey PRIMARY KEY (hotel_id, stay_date)
	`
	restoreForeignKey = `
	ALTER TABLE hotel_daily_prices
		ADD CONSTRAINT hotel_daily_prices_hotel_id_fkey FOREIGN KEY (hotel_id) REFERENCES hotels(id)
	`
)

// Prices are derived from hashes of (seed, hotel, date) instead of random(),
// so the same seed always produces the same data, even with parallel queries.
//
//	$1 from date      $2 to date        $3 first hotel id  $4 last hotel id
//	$5 seed           $6 gap rate       $7 peak dates
const insertPrices = `
WITH city_size AS (
	SELECT city_id, COUNT(*) AS hotels
	FROM hotels
	WHERE deleted_at IS NULL
	GROUP BY city_id
),
hotel_base AS (
	SELECT
		h.id,
		(hashint8extended(h.id, $5) & 2147483647)::float8 / 2147483647 AS band,
		(hashint8extended(h.id, $5 + 1) & 2147483647)::float8 / 2147483647 AS position,
		CASE
			WHEN cs.hotels >= 1000 THEN 1.30
			WHEN cs.hotels >= 200 THEN 1.15
			ELSE 1.00
		END AS city_factor
	FROM hotels h
	JOIN city_size cs ON cs.city_id = h.city_id
	WHERE h.id BETWEEN $3 AND $4
		AND h.deleted_at IS NULL
),
hotel_price AS (
	SELECT
		id,
		city_factor * CASE
			WHEN band < 0.60 THEN 150000 + position * 250000
			WHEN band < 0.90 THEN 400000 + position * 800000
			ELSE 1200000 + position * 3800000
		END AS base
	FROM hotel_base
),
nights AS (
	SELECT
		hp.id AS hotel_id,
		d.day::date AS stay_date,
		hp.base,
		hp.id * 100000 + (d.day::date - DATE '2000-01-01') AS night_key,
		CASE
			WHEN d.day::date = ANY($7::date[]) THEN 1.50
			WHEN EXTRACT(ISODOW FROM d.day) IN (5, 6) THEN 1.25
			ELSE 1.00
		END AS day_factor
	FROM hotel_price hp
	CROSS JOIN generate_series($1::date, $2::date, INTERVAL '1 day') AS d(day)
)
INSERT INTO hotel_daily_prices (hotel_id, stay_date, price)
SELECT
	hotel_id,
	stay_date,
	ROUND((base * day_factor * (0.90 + 0.20 * (hashint8extended(night_key, $5 + 2) & 2147483647)::float8 / 2147483647))::numeric, -3)
FROM nights
WHERE (hashint8extended(night_key, $5 + 3) & 2147483647)::float8 / 2147483647 >= $6
ORDER BY hotel_id, stay_date
`

func main() {
	from := flag.String("from", "2026-01-01", "first stay date (YYYY-MM-DD)")
	to := flag.String("to", "2026-12-31", "last stay date (YYYY-MM-DD)")
	gapRate := flag.Float64("gap-rate", 0.01, "fraction of nights left without a price")
	peaks := flag.String("peaks", "12-20..12-31,01-01..01-02", "comma-separated MM-DD..MM-DD peak ranges priced at x1.5")
	seed := flag.Int64("seed", 42, "random seed, the same seed produces the same data")
	chunk := flag.Int64("chunk", 5000, "number of hotels per INSERT statement")
	reset := flag.Bool("reset", false, "delete all existing prices before seeding")
	maintenanceMem := flag.String("maintenance-work-mem", "1GB", "maintenance_work_mem used to rebuild the primary key")
	flag.Parse()

	fromDate, err := time.Parse(models.DateLayout, *from)
	if err != nil {
		log.Fatalf("Invalid -from %q: %s", *from, err.Error())
	}
	toDate, err := time.Parse(models.DateLayout, *to)
	if err != nil {
		log.Fatalf("Invalid -to %q: %s", *to, err.Error())
	}
	if toDate.Before(fromDate) {
		log.Fatal("-to must not be before -from")
	}
	if *gapRate < 0 || *gapRate >= 1 {
		log.Fatal("-gap-rate must be in [0, 1)")
	}
	if *chunk <= 0 {
		log.Fatal("-chunk must be greater than 0")
	}

	peakDates, err := expandPeaks(*peaks, fromDate, toDate)
	if err != nil {
		log.Fatalf("Invalid -peaks: %s", err.Error())
	}

	conf := config.InitConfig()

	db, err := config.Connect(*conf.DB)
	if err != nil {
		log.Fatalf("Error when connect to database: %s", err.Error())
	}
	defer db.Close()

	// One connection for everything, so session settings apply to every statement.
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		log.Fatalf("Error when open connection: %s", err.Error())
	}
	defer conn.Close()

	if err := run(ctx, conn, *from, *to, *gapRate, peakDates, *seed, *chunk, *reset, *maintenanceMem); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, conn *sql.Conn, from, to string, gapRate float64, peakDates []string, seed, chunk int64, reset bool, maintenanceMem string) (err error) {
	var minID, maxID sql.NullInt64
	err = conn.QueryRowContext(ctx, `SELECT MIN(id), MAX(id) FROM hotels WHERE deleted_at IS NULL`).Scan(&minID, &maxID)
	if err != nil {
		return fmt.Errorf("find hotel id range: %w", err)
	}
	if !minID.Valid {
		return fmt.Errorf("no hotels found; run the hotel seeder first: go run ./cmd/seed/hotels")
	}

	var hasPrices bool
	err = conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM hotel_daily_prices)`).Scan(&hasPrices)
	if err != nil {
		return fmt.Errorf("check existing prices: %w", err)
	}
	if hasPrices {
		if !reset {
			return fmt.Errorf("prices already exist; re-run with -reset to delete them first")
		}
		if _, err := conn.ExecContext(ctx, `TRUNCATE hotel_daily_prices`); err != nil {
			return fmt.Errorf("reset prices: %w", err)
		}
		log.Print("Deleted all existing prices.")
	}

	for _, setting := range []string{
		`SET synchronous_commit = off`,
		fmt.Sprintf(`SET maintenance_work_mem = %s`, pq.QuoteLiteral(maintenanceMem)),
	} {
		if _, err := conn.ExecContext(ctx, setting); err != nil {
			return fmt.Errorf("%s: %w", setting, err)
		}
	}

	if _, err := conn.ExecContext(ctx, dropConstraints); err != nil {
		return fmt.Errorf("drop constraints: %w", err)
	}
	log.Print("Dropped primary key and foreign key for the load.")

	defer func() {
		start := time.Now()
		if restoreErr := restoreConstraints(ctx, conn); restoreErr != nil {
			err = errors.Join(err, fmt.Errorf("restore constraints: %w", restoreErr))
			return
		}
		log.Printf("Restored primary key and foreign key in %s.", time.Since(start).Round(time.Millisecond))
	}()

	started := time.Now()
	var inserted int64
	for lo := minID.Int64; lo <= maxID.Int64; lo += chunk {
		hi := min(lo+chunk-1, maxID.Int64)

		result, err := conn.ExecContext(ctx, insertPrices, from, to, lo, hi, seed, gapRate, pq.Array(peakDates))
		if err != nil {
			return fmt.Errorf("insert prices for hotels %d-%d: %w", lo, hi, err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("count inserted prices: %w", err)
		}
		inserted += rows

		log.Printf("Hotels %d-%d: +%d rows (total %d, %s)", lo, hi, rows, inserted, time.Since(started).Round(time.Second))
	}

	if _, err := conn.ExecContext(ctx, `ANALYZE hotel_daily_prices`); err != nil {
		return fmt.Errorf("analyze: %w", err)
	}

	log.Printf("Done. Inserted %d prices in %s (constraints restored next).", inserted, time.Since(started).Round(time.Second))
	return nil
}

func restoreConstraints(ctx context.Context, conn *sql.Conn) error {
	if _, err := conn.ExecContext(ctx, restorePrimaryKey); err != nil {
		return fmt.Errorf("primary key: %w", err)
	}
	if _, err := conn.ExecContext(ctx, restoreForeignKey); err != nil {
		return fmt.Errorf("foreign key: %w", err)
	}
	return nil
}

// expandPeaks turns "12-20..12-31,01-01..01-02" into every matching date
// between from and to, for each year the range covers.
func expandPeaks(spec string, from, to time.Time) ([]string, error) {
	var dates []string
	if strings.TrimSpace(spec) == "" {
		return dates, nil
	}

	for _, part := range strings.Split(spec, ",") {
		bounds := strings.Split(strings.TrimSpace(part), "..")
		if len(bounds) != 2 {
			return nil, fmt.Errorf("%q must look like MM-DD..MM-DD", part)
		}

		for year := from.Year(); year <= to.Year(); year++ {
			start, err := time.Parse(models.DateLayout, fmt.Sprintf("%d-%s", year, bounds[0]))
			if err != nil {
				return nil, fmt.Errorf("%q: %w", part, err)
			}
			end, err := time.Parse(models.DateLayout, fmt.Sprintf("%d-%s", year, bounds[1]))
			if err != nil {
				return nil, fmt.Errorf("%q: %w", part, err)
			}
			if end.Before(start) {
				return nil, fmt.Errorf("%q: end is before start; split ranges that cross the new year", part)
			}

			for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
				if !d.Before(from) && !d.After(to) {
					dates = append(dates, d.Format(models.DateLayout))
				}
			}
		}
	}

	return dates, nil
}
