# AGENTS.md

Guide for coding agents, and for people, working on ant-examples: runnable projects that show how the [ant](https://github.com/skudra-go/ant) ORM is used in practice. Each example is its own Go module. `README.md` says what each one shows. The examples with an `agents.md` of their own (blog, audit, ledger) have rules for that project: read it before working there.

## How each example gets ant

Every example requires an ant release from the module proxy, with no `replace`, so it shows what users get.

| Example | Needs |
|---|---|
| `starter` | Docker: `docker compose up -d --wait` starts PostgreSQL on port 15432 (`DB_PORT` moves it). `gonew` copies it, so it stays a standalone module |
| `examples/hello` | Go |
| `examples/catalog` | Go: SQLite by default, and any of the five databases through `DATABASE` and `DSN` |
| `examples/routers` | Go: SQLite in pure Go |
| `examples/gorm-to-ant` | Go: `before/` (GORM) and `after/` (ant) both use SQLite in pure Go |
| `examples/dialect-parts` | Go: SQLite in pure Go |
| `examples/blog` | Docker: MySQL on port 13316 |
| `examples/audit`, `examples/ledger` | Docker |
| `examples/conduit` | Docker: `make up` starts PostgreSQL on port 15444; `make spec` also needs `hurl` (or its Docker image on Linux) |
| `examples/tracing` | Docker: `docker compose up -d --wait` starts PostgreSQL on port 15445 and Jaeger on 16686. Its tests skip without PostgreSQL |
| `examples/laravel-go` | Docker: `make up` starts PostgreSQL on port 15443 for the app and its tests |
| `examples/pagila` | PostgreSQL with the Pagila database (`make db`) |
| `examples/listmonk` | PostgreSQL with listmonk's schema (`make install`), and `make upstream` for its SQL |
| `examples/azugo` | PostgreSQL; `TEST_DATABASE_URL` for its tests |

- `make bump VERSION=v0.11.1` moves every example to a release, tidies and vets it. Run the tests after it.
- To work against an unreleased ant, use a git-ignored `go.work` at the root (`go work init ./examples/<name> ../ant`), never a `replace` in `go.mod`. Delete it before you finish.
- Docker builds use the example's own folder as their context and download ant from the module proxy. `Dockerfile.dockerignore` leaves out a local `go.work`.

## Checks

```sh
make fmt     # needs the ant checkout next to this repository, for antfmt
make lint    # antfmt -l, go vet, and golangci-lint in every example
```

Each example's own tests, from its folder:

```sh
go test ./...                                    # hello, catalog, routers
TEST_DATABASE_URL=... go test ./...              # blog, audit, ledger (see each agents.md), azugo
make up && go test ./...                         # laravel-go
docker compose up -d --wait && go test ./...     # tracing
docker compose up -d --wait && make migrate test # starter
make test                                        # pagila, listmonk
```

`make lint` must pass before you finish. Database tests need their server; say which ran.

## Rules

- Write code the way ant does: one field or argument per line when a call wraps, and blank lines around blocks and before a `return`. `make fmt` enforces it.
- The examples teach, so they use ant the way its docs recommend: a session per request for `SaveChanges`, models through probes (`&models.Users.Email`), schema changes through `migrate diff`, and no down migrations.
- `examples/listmonk` ports listmonk, which is AGPL: its schema and SQL come from `scripts/fetch-upstream.sh` at a pinned tag, and no upstream Go code is copied in.
- `examples/pagila` adopts an existing database: its models are written by hand and checked with `drift`, never generated from the database.
- If an example shows a bug in ant, open the issue in the ant repository, with the smallest code that shows it.

## Branches

GitHub Flow on `main`: a branch per change, rebased on `main`, and a pull request with a Conventional Commits title (`fix:`, `feat:`, `docs:`).
