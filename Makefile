BINARY_DIR := bin
SERVER_BIN := $(BINARY_DIR)/server
OUTBOX_BIN := $(BINARY_DIR)/outbox

.PHONY: all build build-server build-outbox run-server run-outbox test test-race test-e2e env lint clean docker-server docker-outbox generate monitoring monitoring-down

all: build

build: build-server build-outbox

build-server:
	go build -o $(SERVER_BIN) ./cmd/server

build-outbox:
	go build -o $(OUTBOX_BIN) ./cmd/outbox

run-server:
	go run ./cmd/server

run-outbox:
	go run ./cmd/outbox

test:
	go test ./...

test-race:
	go test -race ./...

test-e2e:
	go test -v ./internal/e2e/...

env:
	@test -f .env || (cp .env.example .env && echo "Created .env from .env.example")

lint:
	golangci-lint run

docker-server:
	docker build --target server -t outboxer-server .

docker-outbox:
	docker build --target outbox -t outboxer-outbox .

generate:
	go generate ./...
	sqlc generate

monitoring:
	docker compose up -d graphite grafana

monitoring-down:
	docker compose down graphite grafana

clean:
	rm -rf $(BINARY_DIR)
