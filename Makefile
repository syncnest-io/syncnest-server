COMPOSE = docker compose -f deployments/docker-compose.yml
COMPOSE_DEV = $(COMPOSE) -f deployments/docker-compose.dev.yml

.PHONY: build generate test run dev dev-build dev-down web-install web-build web-dev

build:
	go build ./...

generate:
	@test -x web/node_modules/.bin/protoc-gen-es || (echo "run 'make web-install' before 'make generate'"; exit 1)
	buf generate
	buf generate --template buf.gen.web.yaml

test:
	go test ./...

run:
	go run ./cmd serve --config configs/config.toml

dev:
	$(COMPOSE_DEV) up

dev-build:
	$(COMPOSE_DEV) up --build

dev-down:
	$(COMPOSE_DEV) down

web-install:
	npm --prefix web install

web-build:
	npm --prefix web run build

web-dev:
	npm --prefix web run dev
