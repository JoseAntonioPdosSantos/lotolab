.PHONY: build run test

build:
	cd web && npm ci && npm run build
	go build -o lotolab .

run: build
	./lotolab

test:
	go vet ./...
	go test ./...
