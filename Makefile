DB_URL ?= postgres://cryptofolio:cryptofolio@localhost:5432/cryptofolio?sslmode=disable

run:
	APP_ADDR=:8080 DATABASE_URL="$(DB_URL)" JWT_SECRET=dev-secret-change-me LOG_LEVEL=debug \
		go run ./cmd/portfolio-api

test:
	go test ./...

test-race:
	go test -race ./...

# нужна поднятая база: docker compose up -d db
test-integration:
	TEST_DATABASE_URL="$(DB_URL)" go test -tags integration -count=1 ./internal/storage/postgres

lint:
	gofmt -l .
	go vet ./...

up:
	docker compose up -d --build

down:
	docker compose down -v

.PHONY: run test test-race test-integration lint up down
