ALTER TABLE cities
    ADD COLUMN deleted_at TIMESTAMPTZ NULL;

ALTER TABLE hotels
    ADD COLUMN deleted_at TIMESTAMPTZ NULL;

-- Search only ever reads live hotels, so index just those rows.
DROP INDEX IF EXISTS idx_hotels_city_id;

CREATE INDEX idx_hotels_city_id
    ON hotels(city_id)
    WHERE deleted_at IS NULL;
