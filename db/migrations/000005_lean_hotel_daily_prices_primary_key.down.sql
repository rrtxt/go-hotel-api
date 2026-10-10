ALTER TABLE hotel_daily_prices
    DROP CONSTRAINT hotel_daily_prices_pkey;

ALTER TABLE hotel_daily_prices
    ALTER COLUMN hotel_id TYPE BIGINT;

ALTER TABLE hotel_daily_prices
    ADD COLUMN id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY;

ALTER TABLE hotel_daily_prices
    ADD CONSTRAINT uq_hotel_daily_price UNIQUE (hotel_id, stay_date);
