-- Search reads only (hotel_id, stay_date, price), so carrying price in the
-- primary key's leaf entries lets it use an index-only scan and skip the heap.
ALTER TABLE hotel_daily_prices
    DROP CONSTRAINT hotel_daily_prices_pkey;

ALTER TABLE hotel_daily_prices
    ADD CONSTRAINT hotel_daily_prices_pkey
    PRIMARY KEY (hotel_id, stay_date) INCLUDE (price);
