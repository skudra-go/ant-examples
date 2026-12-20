# ant-examples

Small, runnable projects that show how the [ant](https://github.com/skudra-go/ant) ORM is used in practice.

ant is a Go ORM. Models are plain structs, queries are checked by the compiler, and there is no code generation step. Columns are referenced through field pointers such as `&Users.Age` instead of strings, changes are saved through `SaveChanges`, and schema changes are generated from your structs as plain SQL files that you own. hello and dialect-parts run on SQLite with nothing to install. The others run on PostgreSQL in Docker.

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
| [blog](examples/blog/) | A JSON API started from nothing: models, relations, migrations from the first table to a rename, data migrations, a view, seeding, and deployment with Docker | Docker |
| [audit](examples/audit/) | An audit service: tables partitioned by month, events with their affected persons stored apart, retention on a cron schedule that drops old months, and search and reporting across it all | Docker |
| [ledger](examples/ledger/) | Double-entry bookkeeping for several tenants: transfers that are safe to retry, balances the database enforces, an outbox for reliable events, encrypted fields, and concurrency tests | Docker |
| [pagila](examples/pagila/) | ant adopted on an existing database, the Pagila DVD rental sample: hand-written models checked by `drift`, `adopt` and `baseline`, the first migration after them, and the classic Sakila queries checked against plain SQL | PostgreSQL |
| [listmonk](examples/listmonk/) | A slice of a real application's data layer ported to ant: listmonk's subscribers, lists, campaigns, bounces and settings, on the schema and data its own installer makes, with each query checked against listmonk's SQL | PostgreSQL, Docker |
| [azugo](examples/azugo/) | A web service on the azugo framework as a base configuration, and a playground of business logic: a UUID key on every model from one struct, validation errors as a 422, a cursor over a nullable column, optimistic concurrency, bulk inserts with a conflict clause, each with what ant allows, refuses and costs | PostgreSQL |
| [dialect-parts](examples/dialect-parts/) | Migration support with two parts replaced: SQLite tables with a UUID key written `WITHOUT ROWID`, and a money type of the application's own given a column type, checked by ant's own conformance kit | Go 1.27 |
| [laravel-go](examples/laravel-go/) | A Laravel Go app that serves the same API with Laravel's `model` package and with ant, through a small adapter: a shared pool, a session per request, route binding, error statuses and ant's migrations in `laravel migrate`. Written for the Laravel Go team, with the gaps in `FINDINGS.md` | Docker (PostgreSQL) |
| [conduit](examples/conduit/) | The RealWorld "Conduit" API on `net/http`: a session per request, input structs, errors as status codes, many-to-many favorites, follows and tags, soft delete with restore, optimistic concurrency, a transaction around two writes, a statement interceptor, migrations from `migrate diff`, and handler tests. `make spec` runs RealWorld's official Hurl tests | Docker (PostgreSQL) |
| [gorm-to-ant](examples/gorm-to-ant/) | The same small JSON service on GORM and on ant: both on one pool during the move, and the zero-value update the move surfaced | Go 1.27 |

## Run one

**hello** needs only Go:

```sh
git clone https://github.com/skudra-go/ant-examples
cd ant-examples/examples/hello
go run .
```

```text
Created Alice
Alice is 30 and has 2 posts
Happy birthday, Alice
```

The first run takes about 30 seconds, mostly compiling the SQLite driver. Data goes to `hello.db`; delete it to start over.

**blog, audit and ledger** build against an ant checkout next to this repository, so clone both:

```sh
mkdir skudra-go && cd skudra-go
git clone https://github.com/skudra-go/ant
git clone https://github.com/skudra-go/ant-examples
cd ant-examples/examples/blog   # or audit, or ledger
docker compose up --build
```

This starts PostgreSQL, runs the migrations, loads demo data and serves the API on port 8080 (blog), 8081 (audit) or 8082 (ledger). Each example's README lists requests to try.

## Which situation are you in?

**Trying ant for the first time.** Run [hello](examples/hello/), then change it.

**A new project.** Start from the [starter](starter/), which `gonew` copies under your own module path:

```sh
go run golang.org/x/tools/cmd/gonew@latest github.com/skudra-go/ant-examples/starter example.com/myapp
```

For a larger one, read the [blog](examples/blog/). Its README explains the folder layout and why it is laid out that way, and its migration history was generated by the real commands, one model change at a time.

**A service that keeps a lot of data for a limited time.** Read the [audit](examples/audit/) example, which shows partitions, composite keys, and retention.

**Money, or anything else that must never be wrong.** Read the [ledger](examples/ledger/) example, which shows what belongs in the database, what belongs in Go, and how to test the difference.

**A project with a running database and its own migrations.** ant does not generate structs from a database, because the mapping is ambiguous and a person or an AI assistant does it better. It gives you a way to check the work instead: dump your schema, write the models, and let `drift` list what still differs until nothing does. Then `adopt` and `baseline` start the history without touching your data. The [guide](https://skudra.net/migrations/adopting) walks through it, and includes a prompt to give your assistant. The [pagila](examples/pagila/) example does it on a real sample database, and lists what didn't fit.

**Keeping another migration tool.** ant's commands that write SQL need no database, and the files are plain SQL in a common layout, so you can use `diff` and `check` and leave running them to the tool you have.

## Building against a local ant

blog, audit and ledger use the ant checkout next to this repository, which also lets you try them against unreleased changes:

```text
skudra-go/
├── ant/
└── ant-examples/
```

You need Go 1.27 or later to work on an example outside Docker. To change one, `make fmt` lays out the code, and `make lint` checks it. Both need [golangci-lint](https://golangci-lint.run) v2.
