MIGRATIONS_DIR := db/migrations
steps ?= 1

# Load database configuration

ifneq (,$(wildcard .env))
include .env
export DB_HOST DB_PORT DB_USER DB_PASSWORD DB_NAME DB_SSLMODE
endif

# Build PostgreSQL connection URL

DATABASE_URL := postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/$(DB_NAME)?sslmode=$(if $(DB_SSLMODE),$(DB_SSLMODE),disable)

MIGRATE := migrate -path "$(MIGRATIONS_DIR)" -database "$(DATABASE_URL)"

.PHONY: migrate-create migrate-up migrate-down docker-up docker-down docker-seed loadtest

migrate-create:
ifndef name
	$(error Usage: make migrate-create name=create_users_table)
endif
	migrate create -ext sql -dir $(MIGRATIONS_DIR) -seq $(name)

migrate-up:
	$(MIGRATE) up

migrate-down:
	$(MIGRATE) down $(steps)

# Load test environment (docker-compose.yml)

DOCKER_DB_ENV := DB_HOST=localhost DB_PORT=55432 DB_USER=postgres DB_PASSWORD=postgres DB_NAME=hotel-api
COMPOSE ?= docker compose
PRICE_FROM ?= 2026-10-01
PRICE_TO ?= 2027-09-30
profile ?= load
dates ?= realistic
script ?= search.js

docker-up:
	$(COMPOSE) up -d --build

docker-down:
	$(COMPOSE) down

docker-seed:
	$(DOCKER_DB_ENV) go run ./cmd/seed/cities
	$(DOCKER_DB_ENV) go run ./cmd/seed/hotels -reset
	$(DOCKER_DB_ENV) go run ./cmd/seed/prices -reset -maintenance-work-mem 256MB -from $(PRICE_FROM) -to $(PRICE_TO)
	$(COMPOSE) exec postgres psql -U postgres -d hotel-api -c "VACUUM ANALYZE"

loadtest:
	$(COMPOSE) --profile loadtest run --rm -e PROFILE=$(profile) -e DATE_MIX=$(dates) k6 run -o experimental-prometheus-rw $(script)
