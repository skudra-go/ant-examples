# dialect-parts

A SQLite shop whose migration support has two of its five parts replaced, and keeps the other three. It shows how to change what ant's migrations write for a built-in database, and the same steps give migrations to a dialect of your own.

```sh
go run ./cmd/migrate up
go run .
```

```text
Applied 0001_create_shop (1ms)
Sold Lamp for 24.99
```

## What it changes

ant's migration support for a database, `schema.Dialect`, is made of five parts: Names, Types, DDL, Inspector and Runner. [`parts/parts.go`](parts/parts.go) takes SQLite's and replaces two:

- **DDL.** A table whose key is not an integer is `WITHOUT ROWID`, which [SQLite recommends](https://www.sqlite.org/withoutrowid.html) for a UUID key: the rows are stored in key order, with no second index from the key to a rowid. `items`, keyed by a UUIDv7, gets it; `sales`, keyed by an integer the database counts, does not.
- **Types.** `money.Money`, a type of this application, is an integer column of cents, so no model has to name its type.

Each new part embeds the one it replaces and overrides one method. The other parts reach it through the dialect, so the table SQLite rebuilds for a change its `ALTER TABLE` cannot make is created by the new DDL too, and stays `WITHOUT ROWID`.

```go
m, err := schema.Of(sqlite.Dialect)
m.DDL = ddl{m.DDL}
m.Types = types{m.Types}
```

The application and the migrate program both get it with `ant.WithMigrations(m)`: [`main.go`](main.go) and [`cmd/migrate/main.go`](cmd/migrate/main.go). The generated migration is in [`migrations/versions`](migrations/versions/0001_create_shop.up.sql).

## How it is checked

[`parts/parts_test.go`](parts/parts_test.go) runs `schematest.Run`, the checks ant runs on its own dialects, on the replaced parts: every change a model goes through migrates, keeps its rows, and leaves no drift. It also checks the models' tables, and that a rebuilt table stays `WITHOUT ROWID`.

```sh
go test ./...
```

## ant version

It needs migration support made of parts, which is not released yet, so `go.mod` builds against an ant checkout beside this repository (`replace github.com/skudra-go/ant => ../../../ant`). Once ant is tagged with it, the `replace` goes.
