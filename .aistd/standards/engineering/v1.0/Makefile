SHELL := /bin/sh
.DEFAULT_GOAL := help
APP ?= all
REGISTRY ?= example.invalid/team
IMAGE_TAG ?= dev
ENV ?= dev

.PHONY: help setup check test build dev-api dev-web docker-build up down logs config release-image size-report
help:
	@printf '%s\n' 'setup | check | test | build | dev-api | dev-web | docker-build | up | down | logs | config | release-image | size-report'
setup:
	cd apps/web && npm install
check:
	./scripts/check.sh

test:
	cd apps/api && go test ./...
	cd apps/web && npm run test
build:
	./scripts/build.sh

dev-api:
	cd apps/api && go run ./cmd/server

dev-web:
	cd apps/web && npm run dev

docker-build:
	docker build -f apps/api/Dockerfile -t local/standard-api:dev apps/api
	docker build -f apps/web/Dockerfile -t local/standard-web:dev apps/web

config:
	docker compose --env-file deploy/.env -f deploy/compose.yaml config
up:
	docker compose --env-file deploy/.env -f deploy/compose.yaml up -d --build

down:
	docker compose --env-file deploy/.env -f deploy/compose.yaml down
logs:
	docker compose --env-file deploy/.env -f deploy/compose.yaml logs -f

release-image:
	REGISTRY='$(REGISTRY)' IMAGE_TAG='$(IMAGE_TAG)' ./scripts/publish.sh
size-report:
	./scripts/size-report.sh
