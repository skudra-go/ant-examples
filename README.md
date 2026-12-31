# ant-examples

Runnable projects built on [ant](https://github.com/skudra-go/ant), the typed Go ORM: a one-file start on SQLite, a catalog that runs on five databases, one API on five routers, a traced API with Jaeger, a blog API on MySQL, an audit service, a multi-tenant ledger, a sample database adopted as it is, part of a real application ported, and a web service.

New to ant? [Why trust ant](https://antorm.dev/proof) has its tests, benchmarks and record so far, and [Laravel Go ORM](https://antorm.dev/blog/laravel-go-orm) walks through one of these examples.

In ant, models are plain structs, queries are checked by the compiler, and there is no code generation step. Columns are pointers to struct fields such as `&Users.Age` instead of strings, an approach ant calls [field probes](https://antorm.dev/models/field-probes). Changes are saved through `SaveChanges`, and schema changes are written from your structs as plain SQL files that you own. hello, catalog and routers run on SQLite with nothing to install, and catalog on PostgreSQL, MySQL, MariaDB and SQL Server too. blog is on MySQL. Most of the others use PostgreSQL, and their compose files bring it.

```go
adults, err := db.Users.
    Where(ant.Gt(&Users.Age, 18)). // ant.Gt(&Users.Age, "18") does not compile
    Include(&Users.Posts).         // batched, no N+1
    All(ctx)
```

## Examples

| Example | Shows | Needs |
| --- | --- | --- |
| [starter](starter/) | A project to start from with `gonew`: models with a relation, `cmd/migrate` and a first generated migration, a `net/http` server with a session per request, errors mapped to statuses, tests on `anttest.Isolate`, a Dockerfile, docker-compose and a Makefile | Docker |
| [hello](examples/hello/) | ant in one file on SQLite: models, a relation, a typed query, `SaveChanges` | Go 1.27 |
| [catalog](examples/catalog/) | One program on PostgreSQL, MySQL, MariaDB, SQLite and SQL Server: typed queries inside a JSON column, search text taken as typed, which constraint a write broke, a bulk import that checks its rows, and tests that fail on N+1 queries | Go 1.27 |
| [routers](examples/routers/) | One small API on `net/http`, chi, Gin, Echo and Fiber: which context to give ant, a `PUT` that writes a whole row next to a `PATCH` that writes what changed, errors as status codes, and what happens to a query when the client leaves | Go 1.27 |
| [tracing](examples/tracing/) | OpenTelemetry end to end, with chi and Jaeger: a trace of each request with its route, its transaction and every statement, the same list with and without an N+1, a failed insert that keeps its values out of the trace, and tests that check the spans | Docker (PostgreSQL, Jaeger) |
| [blog](examples/blog/) | A JSON API on MySQL, started from nothing: models, relations, migrations from the first table to a rename, data migrations, a view, seeding, and deployment with Docker | Docker |
| [audit](examples/audit/) | An audit service: tables partitioned by month, events with their affected persons stored apart, retention on a cron schedule that drops old months, and search and reporting across it all | Docker |
| [ledger](examples/ledger/) | Double-entry bookkeeping for several tenants: transfers that are safe to retry, balances the database enforces, an outbox for reliable events, encrypted fields, and concurrency tests | Docker |
| [pagila](examples/pagila/) | ant adopted on an existing database, the Pagila DVD rental sample: hand-written models checked by `drift`, `adopt` and `baseline`, the first migration after them, and the classic Sakila queries checked against plain SQL | PostgreSQL |
| [listmonk](examples/listmonk/) | A slice of a real application's data layer ported to ant: listmonk's subscribers, lists, campaigns, bounces and settings, on the schema and data its own installer makes, with each query checked against listmonk's SQL | PostgreSQL, Docker |
| [azugo](examples/azugo/) | A web service on the azugo framework as a base configuration, and a playground of business logic: a UUID key on every model from one struct, validation errors as a 422, a cursor over a nullable column, optimistic concurrency, bulk inserts with a conflict clause, each with what ant allows, refuses and costs | PostgreSQL |
| [dialect-parts](examples/dialect-parts/) | Migration support with two parts replaced: SQLite tables with a UUID key written `WITHOUT ROWID`, and a money type of the application's own given a column type, checked by ant's own conformance kit | Go 1.27 |
| [laravel-go](examples/laravel-go/) | A Laravel Go app that serves the same API with Laravel's `model` package and with ant, through a small adapter: one transaction for both, a session per request, route binding, error statuses and ant's migrations in `laravel migrate`. Written for the Laravel Go team, with the gaps in `FINDINGS.md` | Docker (PostgreSQL) |
| [conduit](examples/conduit/) | The RealWorld "Conduit" API on `net/http`: a session per request, input structs, errors as status codes, many-to-many favorites, follows and tags, soft delete with restore, optimistic concurrency, a transaction around two writes, a statement interceptor, migrations from `migrate diff`, and handler tests. `make spec` runs RealWorld's official Hurl tests | Docker (PostgreSQL) |
| [gorm-to-ant](examples/gorm-to-ant/) | The same small JSON service on GORM and on ant: both on one pool during the move, the zero-value update the move surfaced, and what `Save` and `Update` do with a `PUT` | Go 1.27 |

## Run one

hello needs only Go:

```sh
go run github.com/skudra-go/ant-examples/examples/hello@latest
```

```text
Created Alice
Alice is 30 and has 2 posts
Happy birthday, Alice
```

The first run takes about 30 seconds, mostly compiling the SQLite driver. Data goes to `hello.db` in the current folder; delete it to start over. To change the program, clone this repository and run `go run .` in `examples/hello`.

blog, audit and ledger need Docker:

```sh
git clone https://github.com/skudra-go/ant-examples
cd ant-examples/examples/blog   # or audit, or ledger
docker compose up --build
```

This starts the database (MySQL for blog, PostgreSQL for the other two), runs the migrations, loads demo data and serves the API on port 8080 (blog), 8081 (audit) or 8082 (ledger). Each example's README lists requests to try. pagila, listmonk and azugo say in their READMEs what they need.

## Where to start

[Choose your path](https://antorm.dev/choose-your-path) on the docs site matches each situation to an example and to the pages to read first.

**A new project.** Start from the [starter](starter/), which `gonew` copies under your own module path:

```sh
go run golang.org/x/tools/cmd/gonew@latest github.com/skudra-go/ant-examples/starter example.com/myapp
```

For a larger one, read the [blog](examples/blog/). Its README explains the folder layout and why it is laid out that way, and its migration history was generated by the real commands, one model change at a time.

**A service that keeps a lot of data for a limited time.** Read the [audit](examples/audit/) example, which shows partitions, composite keys, and retention.

**Money, or anything else that must never be wrong.** Read the [ledger](examples/ledger/) example, which shows what belongs in the database, what belongs in Go, and how to test the difference.

**A project with a running database and its own migrations.** ant does not generate structs from a database, because the mapping is ambiguous and a person or an AI assistant does it better. It gives you a way to check the work instead: dump your schema, write the models, and let `drift` list what still differs until nothing does. Then `adopt` and `baseline` start the history without touching your data. The [guide](https://antorm.dev/migrations/adopting) walks through it, and includes a prompt to give your assistant. The [pagila](examples/pagila/) example does it on a real sample database, and lists what didn't fit.

**Keeping another migration tool.** ant's commands that write SQL need no database, and the files are plain SQL in a common layout, so you can use `diff` and `check` and leave running them to the tool you have.

## Building against a local ant

Each example requires an ant release in its `go.mod`. To try one against an ant checkout, unreleased changes included, clone ant next to this repository and add a `go.work` here, which git ignores:

```sh
go work init ./examples/blog ../ant   # or any other example
```

`go run`, `go build` and `go test` in that example then use the checkout. Docker builds leave `go.work` out and use the release. Delete `go.work` to go back.

You need Go 1.27 or later to work on an example outside Docker. To change one, `make fmt` lays out the code, `make lint` checks it, and `make bump VERSION=v0.18.2` moves every example to an ant release. Both need [golangci-lint](https://golangci-lint.run) v2 and the ant checkout next to this repository, for antfmt.
