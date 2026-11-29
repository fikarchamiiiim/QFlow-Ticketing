ifneq (,$(wildcard .env))
	include .env
	export
endif

.PHONY: up up-all down migrate-up migrate-down seed test lint run-api run-iot-sim check-fe build-fe load-test check-all

up:
	docker compose up -d postgres redis mosquitto

up-all:
	docker compose up -d --build

down:
	docker compose down

migrate-up:
	cd backend && go run ./cmd/migrate up

migrate-down:
	cd backend && go run ./cmd/migrate down

seed:
	cd backend && go run ./cmd/seeder

test:
	cd backend && go test -race -v ./...

lint:
	cd backend && golangci-lint run ./...

run-api:
	cd backend && go run ./cmd/api

run-iot-sim:
	cd backend && go run ./cmd/iot-sim

check-fe:
	cd frontend && npm run check

build-fe:
	cd frontend && npm run build

load-test:
	docker run --rm --network host -v $(PWD)/deploy/k6:/scripts grafana/k6 run /scripts/queue_load_test.js

check-all: test lint check-fe build-fe
