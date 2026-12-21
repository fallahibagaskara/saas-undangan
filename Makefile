# Makefile — SaaS Undangan Digital (monorepo app/)
# Target Go berjalan di services/api. Toolchain Go diasumsikan ada di PATH.

API_DIR := services/api

.PHONY: dev worker migrate build test lint vet sqlc schema openapi db-up db-down tidy

## dev: jalankan API (mode api) — butuh .env / env DSN terisi
dev:
	cd $(API_DIR) && APP_MODE=api go run ./cmd/server

## worker: jalankan River worker (mode worker)
worker:
	cd $(API_DIR) && APP_MODE=worker go run ./cmd/server

## migrate: goose up + migrasi River (mode migrate, kredensial saas_migrate)
migrate:
	cd $(API_DIR) && APP_MODE=migrate go run ./cmd/server

## build: kompilasi semua paket
build:
	cd $(API_DIR) && go build ./...

## test: unit test
test:
	cd $(API_DIR) && go test ./...

## vet + lint ringan
vet:
	cd $(API_DIR) && go vet ./...
lint: vet

## sqlc: generate ulang kode query dari db/queries + db/schema.sql
sqlc:
	cd $(API_DIR) && sqlc generate

## schema: segarkan db/schema.sql dari migrasi goose (sumber untuk sqlc)
schema:
	cd $(API_DIR) && ./scripts/extract-schema.sh

## openapi: regenerasi snapshot kontrak API docs/openapi.json (gerbang CI C-1;
## jalankan hanya untuk perubahan API yang disengaja, lalu commit diff-nya)
openapi:
	cd $(API_DIR) && UPDATE_OPENAPI_SNAPSHOT=1 go test ./internal/httpapi/ -run TestOpenAPISnapshotMatchesGolden -count=1

## tidy: rapikan go.mod/go.sum
tidy:
	cd $(API_DIR) && go mod tidy

## db-up / db-down: PostgreSQL 16 dev via docker compose
db-up:
	docker compose -f infra/docker-compose.yml up -d

db-down:
	docker compose -f infra/docker-compose.yml down
