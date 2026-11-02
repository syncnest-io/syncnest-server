.PHONY: build generate test run

build:
	go build ./...

generate:
	buf generate

test:
	go test ./...

run:
	go run ./cmd/syncnest serve --config configs/config.toml
