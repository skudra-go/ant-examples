# docker compose up -d && make migrate && make test && make run
#
# The targets connect to the PostgreSQL in docker-compose.yml. Set DATABASE_URL
# and TEST_DATABASE_URL to use another, or DB_PORT if you moved the container's
# port.

DB_PORT ?= 15432
DATABASE_URL ?= postgres://app:app@127.0.0.1:$(DB_PORT)/app?sslmode=disable
TEST_DATABASE_URL ?= postgres://app:app@127.0.0.1:$(DB_PORT)/app_test?sslmode=disable

export DATABASE_URL
export TEST_DATABASE_URL

.PHONY: run test migrate diff status check build docker

## run: serve the API on :8080
run:
	go run ./cmd/server

## test: run the tests, each in a transaction that rolls back
test:
	go test -count=1 ./...

## migrate: apply pending migrations
migrate:
	go run ./cmd/migrate up

## diff: write a migration for what changed in the models: make diff name=add_due_date
diff:
	@test -n "$(name)" || (echo 'usage: make diff name=add_due_date' && exit 1)
	go run ./cmd/migrate diff $(name)

## status: list the migrations and whether each has run
status:
	go run ./cmd/migrate status

## check: fail if a model changed with no migration, for CI
check:
	go run ./cmd/migrate check

## build: build both programs into bin/
build:
	go build -o bin/ ./cmd/...

## docker: build the image
docker:
	docker build -t starter .
