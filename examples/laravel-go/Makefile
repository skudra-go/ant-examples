# Every target runs the application through go run, so the Laravel CLI is
# optional: laravel migrate and go run . migrate are the same command.

.PHONY: up migrate serve test typo vet

# up starts PostgreSQL, and makes .env with an application key the first time.
up:
	docker compose up -d --wait
	@test -f .env || (cp .env.example .env && go run . key:generate -n)

# migrate runs Laravel's migrations and ant's, in one history.
migrate:
	go run . migrate --force

serve:
	go run .

test:
	go test -count=1 ./...

# typo shows the build failing on ant's two misspellings, and on nothing else.
typo:
	@echo 'go build -tags typo ./typo'
	@! go build -tags typo ./typo

# vet runs go vet with antvet, which checks ant's probes and sessions.
vet:
	go vet -vettool=$$(go env GOPATH)/bin/antvet ./...
