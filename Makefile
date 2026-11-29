.PHONY: build generate test run dev web-install web-build web-dev

build:
	go build ./...

generate:
	@test -x web/node_modules/.bin/protoc-gen-es || (echo "run 'make web-install' before 'make generate'"; exit 1)
	buf generate

test:
	go test ./...

run:
	go run ./cmd serve --config configs/config.toml

dev:
	go tool gowatch

web-install:
	npm --prefix web install

web-build:
	npm --prefix web run build

web-dev:
	npm --prefix web run dev
