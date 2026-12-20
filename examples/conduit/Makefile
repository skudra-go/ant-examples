# Every target runs the application through go run or go test, so there is
# nothing to install but Go and Docker.

.PHONY: up down run migrate diff test spec vet

PORT ?= 8080

# up starts PostgreSQL on port 55444 and waits until it accepts connections.
up:
	docker compose up -d --wait

# down stops PostgreSQL. Add -v to docker compose down to drop its data.
down:
	docker compose down

# run serves the API on :$(PORT). The server applies the migrations on start.
run:
	ADDR=:$(PORT) go run ./cmd/server

# migrate applies the migrations without starting the server.
migrate:
	go run ./cmd/migrate up

# diff writes the next migration from what changed in internal/models:
# make diff name=add_bio
diff:
	go run ./cmd/migrate diff $(name)

# test runs the handler tests against the PostgreSQL from make up. They skip,
# and say so, when it is not reachable.
test:
	go test -count=1 ./...

# spec downloads the official RealWorld Hurl tests at a pinned commit, starts
# the server, runs them, and stops the server.
spec: up
	PORT=$(PORT) bash scripts/spec.sh

# vet runs go vet with antvet, which checks ant's probes and sessions.
vet:
	go vet -vettool=$$(go env GOPATH)/bin/antvet ./...
