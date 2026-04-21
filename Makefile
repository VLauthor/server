.PHONY: tidy generate sqlc migrate-up migrate-down seed docker-up docker-down docker-build run dev lint

BIN_DIR := $(CURDIR)/bin
export PATH := $(BIN_DIR):$(PATH)

tidy:
	go mod tidy

SQLC ?= ./bin/sqlc

sqlc:
	@test -x "$(SQLC)" || (echo "Place sqlc v1.28.0 binary at $(SQLC) (see https://github.com/sqlc-dev/sqlc/releases) or set SQLC=path/to/sqlc" >&2; exit 1)
	"$(SQLC)" generate

generate: sqlc

migrate-up:
	migrate -path sql/migrations -database "$${DATABASE_URL:-postgres://app:app@localhost:5432/subscriptions?sslmode=disable}" up

migrate-down:
	migrate -path sql/migrations -database "$${DATABASE_URL:-postgres://app:app@localhost:5432/subscriptions?sslmode=disable}" down 1

SEED_FILES := $(sort $(wildcard sql/seed/*.sql))

seed:
	@if [ -z "$(SEED_FILES)" ]; then echo "No .sql files in sql/seed" >&2; exit 1; fi
	@DB_URL="$${DATABASE_URL:-postgres://app:app@localhost:5432/subscriptions?sslmode=disable}"; \
	set -e; \
	for f in $(SEED_FILES); do \
	  echo "==> $$f"; \
	  psql "$$DB_URL" -v ON_ERROR_STOP=1 -f "$$f"; \
	done

docker-up:
	docker compose -f deploy/docker-compose.yml up -d --build

docker-down:
	docker compose -f deploy/docker-compose.yml down

docker-build:
	docker compose -f deploy/docker-compose.yml build api

run:
	go run ./cmd/api

dev: migrate-up
	air -c .air.toml

lint:
	go vet ./...

build:
	go build -o bin/api ./cmd/api
