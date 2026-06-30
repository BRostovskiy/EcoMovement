SHELL := /bin/bash
DSN   ?= postgres://evcp:evcp@localhost:5432/evcp?sslmode=disable
GO    ?= go

# `make migrate` runs the compose service by default; see README for override.
MIGRATE ?= docker compose run --rm migrate

.PHONY: help up down logs build generate migrate run run-sqlite \
        test test-it cover cover-it bench lint tidy clean

# Packages eligible for coverage: internal/* minus generated mocks.
COVER_PKGS := $(shell $(GO) list ./internal/... | grep -v /mocks | tr '\n' ' ')

help:
	@echo "Targets:"
	@echo "  up           docker compose: postgres + migrate + api"
	@echo "  down         stop everything (volumes preserved)"
	@echo "  generate     regenerate gomock mocks (go generate ./...)"
	@echo "  migrate      apply migrations against \$$DSN via golang-migrate"
	@echo "  build        build the api binary into ./bin"
	@echo "  run          run api locally against Postgres \$$DSN on :8080"
	@echo "  run-sqlite   run api locally on SQLite (no Docker) on :8080"
	@echo "  test         unit tests (no docker)"
	@echo "  test-it      include integration tests (testcontainers spawn postgres)"
	@echo "  cover        unit-test coverage (excludes cmd/* and mocks)"
	@echo "  cover-it     full coverage incl. integration tests (needs docker)"
	@echo "  bench        run benchmarks (haversine / bounding box)"
	@echo "  lint         golangci-lint"
	@echo "  tidy         go mod tidy"

up:
	docker compose up -d --wait postgres
	docker compose run --rm migrate
	docker compose up -d api

down:
	docker compose down

logs:
	docker compose logs -f api

generate:
	$(GO) generate ./...

build:
	mkdir -p bin
	$(GO) build -o bin/api ./cmd/api

migrate:
	$(MIGRATE)

run: build
	DB_DRIVER=postgres DB_DSN="$(DSN)" HTTP_ADDR=:8080 LOG_FORMAT=text ./bin/api

run-sqlite: build
	DB_DRIVER=sqlite DB_PATH=evcp.db HTTP_ADDR=:8080 LOG_FORMAT=text ./bin/api

test:
	$(GO) test -short -race ./...

test-it:
	$(GO) test -race -tags=integration ./...

cover:
	$(GO) test -short -race -coverprofile=cover.out $(COVER_PKGS)
	$(GO) tool cover -func=cover.out | tail -1

cover-it:
	$(GO) test -race -tags=integration -coverprofile=cover.out $(COVER_PKGS)
	$(GO) tool cover -func=cover.out | tail -1

bench:
	$(GO) test -run=^$$ -bench=. -benchmem ./internal/spatial/...

lint:
	golangci-lint run

tidy:
	$(GO) mod tidy

clean:
	rm -rf bin cover.out evcp.db
