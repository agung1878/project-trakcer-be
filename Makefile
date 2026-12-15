.PHONY: run migrate test check build fmt
run:
	go run ./cmd/server
migrate:
	go run ./cmd/migrate
test:
	go test ./...
check:
	go vet ./...
build:
	go build -o bin/tracker ./cmd/server
	go build -o bin/migrate ./cmd/migrate
fmt:
	gofmt -w cmd internal migrations
