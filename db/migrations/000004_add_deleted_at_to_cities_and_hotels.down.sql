DROP INDEX IF EXISTS idx_hotels_city_id;

CREATE INDEX idx_hotels_city_id
    ON hotels(city_id);

ALTER TABLE hotels
    DROP COLUMN IF EXISTS deleted_at;

ALTER TABLE cities
    DROP COLUMN IF EXISTS deleted_at;
