# ant-examples

Runnable projects built on [ant](https://github.com/skudra-go/ant), the typed Go ORM: a one-file start on SQLite, a blog API, an audit service, a multi-tenant ledger, a sample database adopted as it is, part of a real application ported, and a web service.

In ant, models are plain structs, queries are checked by the compiler, and there is no code generation step. Columns are field pointers such as `&Users.Age` instead of strings, changes are saved through `SaveChanges`, and schema changes are written from your structs as plain SQL files that you own. hello runs on SQLite with nothing to install. The others need PostgreSQL, and blog, audit and ledger bring their own in Docker.

```go
adults, err := db.Users.
    Where(ant.Gt(&Users.Age, 18)). // ant.Gt(&Users.Age, "18") does not compile
    Include(&Users.Posts).         // batched, no N+1
    All(ctx)
```

## Examples

| Example | Shows | Needs |
| --- | --- | --- |
| [hello](examples/hello/) | ant in one file on SQLite: models, a relation, a typed query, `SaveChanges` | Go 1.27 |
| [blog](examples/blog/) | A JSON API started from nothing: models, relations, migrations from the first table to a rename, data migrations, a view, seeding, and deployment with Docker | Docker |
| [audit](examples/audit/) | An audit service: tables partitioned by month, events with their affected persons stored apart, retention on a cron schedule that drops old months, and search and reporting across it all | Docker |
| [ledger](examples/ledger/) | Double-entry bookkeeping for several tenants: transfers that are safe to retry, balances the database enforces, an outbox for reliable events, encrypted fields, and concurrency tests | Docker |
| [pagila](examples/pagila/) | ant adopted on an existing database, the Pagila DVD rental sample: hand-written models checked by `drift`, `adopt` and `baseline`, the first migration after them, and the classic Sakila queries checked against plain SQL | PostgreSQL |
| [listmonk](examples/listmonk/) | A slice of a real application's data layer ported to ant: listmonk's subscribers, lists, campaigns, bounces and settings, on the schema and data its own installer makes, with each query checked against listmonk's SQL | PostgreSQL, Docker |
| [azugo](examples/azugo/) | A web service on the azugo framework as a base configuration, and a playground of business logic: a UUID key on every model from one struct, validation errors as a 422, a cursor over a nullable column, optimistic concurrency, bulk inserts with a conflict clause, each with what ant allows, refuses and costs | PostgreSQL |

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

This starts PostgreSQL, runs the migrations, loads demo data and serves the API on port 8080 (blog), 8081 (audit) or 8082 (ledger). Each example's README lists requests to try. pagila, listmonk and azugo say in their READMEs what they need.

## Where to start

[Choose your path](https://skudra.net/choose-your-path) on the docs site matches each situation to an example and to the pages to read first.

- Trying ant for the first time: run [hello](examples/hello/), then change it.
- A new project: the [blog](examples/blog/). Its README explains the folder layout and why, and its migration history was made with the real commands, one model change at a time.
- Data kept for a set time: [audit](examples/audit/), with monthly partitions, composite keys and retention that drops whole months.
- Money, or anything else that must never be wrong: [ledger](examples/ledger/), which shows what belongs in the database, what belongs in Go, and how to test both.
- A database you already run: [pagila](examples/pagila/) adopts a sample database, and [listmonk](examples/listmonk/) a real application's schema. ant doesn't generate structs from a database. You write them, and `drift` lists what still differs until nothing does. The [guide](https://skudra.net/guides/existing-database) walks through it.
- Another migration tool: `diff` and `check` need no database and write plain SQL in a common layout, so ant can write the files while your tool runs them. [Database migrations in Go](https://skudra.net/guides/migrations-in-go) shows how with goose and golang-migrate.
- A web service: [azugo](examples/azugo/), a starting configuration and a playground of business rules.

## Building against a local ant

Each example requires an ant release in its `go.mod`. To try one against an ant checkout, unreleased changes included, clone ant next to this repository and add a `go.work` here, which git ignores:

```sh
go work init ./examples/blog ../ant   # or any other example
```

`go run`, `go build` and `go test` in that example then use the checkout. Docker builds leave `go.work` out and use the release. Delete `go.work` to go back.

You need Go 1.27 or later to work on an example outside Docker. To change one, `make fmt` lays out the code, and `make lint` checks it. Both need [golangci-lint](https://golangci-lint.run) v2 and the ant checkout next to this repository, for antfmt.
