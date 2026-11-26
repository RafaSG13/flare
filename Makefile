.PHONY: vet test build run check demo-import demo-clean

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

demo-import:
	sh assets/demo/import.sh

demo-clean:
	sh assets/demo/clean.sh
