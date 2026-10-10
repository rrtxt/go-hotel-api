-- Prices are always addressed by (hotel_id, stay_date), so use that as the
-- primary key and drop the unused surrogate id and its index.
ALTER TABLE hotel_daily_prices
    DROP CONSTRAINT hotel_daily_prices_pkey;

ALTER TABLE hotel_daily_prices
    DROP CONSTRAINT uq_hotel_daily_price;

ALTER TABLE hotel_daily_prices
    DROP COLUMN id;

-- INT next to DATE packs into 8 bytes without padding.
ALTER TABLE hotel_daily_prices
    ALTER COLUMN hotel_id TYPE INT;

ALTER TABLE hotel_daily_prices
    ADD CONSTRAINT hotel_daily_prices_pkey PRIMARY KEY (hotel_id, stay_date);
