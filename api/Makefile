SHELL := /bin/bash
APP   := api

.PHONY: build run test docker

build:
	go build -trimpath -ldflags "-s -w" -o bin/$(APP) ./cmd/$(APP)

run:
	go run ./cmd/$(APP)

test:
	go test ./... -race -count=1

docker:
	docker build -t energychain/explorer-api:dev .
