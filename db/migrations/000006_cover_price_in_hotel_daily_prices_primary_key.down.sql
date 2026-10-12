ALTER TABLE hotel_daily_prices
    DROP CONSTRAINT hotel_daily_prices_pkey;

ALTER TABLE hotel_daily_prices
    ADD CONSTRAINT hotel_daily_prices_pkey PRIMARY KEY (hotel_id, stay_date);
