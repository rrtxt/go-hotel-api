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

.PHONY: migrate-create migrate-up migrate-down

migrate-create:
ifndef name
	$(error Usage: make migrate-create name=create_users_table)
endif
	migrate create -ext sql -dir $(MIGRATIONS_DIR) -seq $(name)

migrate-up:
	$(MIGRATE) up

migrate-down:
	$(MIGRATE) down $(steps)
