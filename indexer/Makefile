SHELL := /bin/bash
APP   := indexer
PKG   := energychain/explorer/indexer

.PHONY: build run migrate migrate-down test docker

build:
	go build -trimpath -ldflags "-s -w" -o bin/$(APP) ./cmd/$(APP)

run:
	go run ./cmd/$(APP)

migrate:
	@if [ -z "$$DATABASE_URL" ]; then echo "DATABASE_URL not set"; exit 1; fi
	go run ./cmd/migrate up

migrate-down:
	go run ./cmd/migrate down 1

test:
	go test ./... -race -count=1

docker:
	docker build -t energychain/explorer-indexer:dev .
