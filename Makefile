.PHONY: vet test build run check

vet:
	go vet ./...

test:
	go test -race ./...

build:
	go fmt ./...
	go build -o bin/flare ./cmd/flare

run:
	go run ./cmd/flare

check: vet test build
