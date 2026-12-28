# Catalog

One program on five databases: PostgreSQL, MySQL, MariaDB, SQLite and SQL Server. The models and queries name no database. Only [catalog/open.go](catalog/open.go) does, where a dialect and a driver are chosen. Needs Go 1.27 or later.

```sh
go run .
```

```text
Added Tent, 100% cotton
TENT-1: Tent, 100% cotton, 4200 g, 2 reviews, from sqlite
```

That was SQLite. Start another database and run the same code on it:

```sh
docker compose --profile mysql up -d --wait
DATABASE=mysql DSN='root:catalog@tcp(127.0.0.1:15451)/catalog?parseTime=true' go run .
```

| `DATABASE` | `DSN` with the compose file |
| --- | --- |
| `sqlite` | none: `catalog.db` in this folder is the default |
| `postgres` | `postgres://catalog:catalog@127.0.0.1:15450/catalog?sslmode=disable` |
| `mysql` | `root:catalog@tcp(127.0.0.1:15451)/catalog?parseTime=true` |
| `mariadb` | `root:catalog@tcp(127.0.0.1:15452)/catalog?parseTime=true` |
| `sqlserver` | `sqlserver://sa:Catalog_1@127.0.0.1:15453?database=master&encrypt=disable` |

## What to look at

**Typed queries inside a JSON column.** `Specs` is one JSON document, and `&Products.Specs.V.Maker.Country` is a path in it. `Search` filters and sorts by such paths. Rename a field and the query stops compiling. ([catalog.go](catalog/catalog.go))

**Search text, as it was typed.** `ant.IContains` finds "100% cotton" for someone who typed `100%`. With `Like`, their percent sign would be a wildcard.

**Which constraint broke.** `ant.ConstraintName` tells a taken SKU from any other violation. SQLite doesn't name it, so `skuTaken` asks for the columns there.

**A whole product, written over the old one.** `Replace` hands an edited product to `db.Products.Update`, which writes every column to the row with its ID, on every database. No session, and no read first.

**A bulk import that checks its rows.** `InsertMany` runs the model's rules on every row before it sends anything, so a product with no name refuses the import, and nothing is stored.

**Tests that fail on N+1 queries.** [The tests](catalog/catalog_test.go) run on `anttest.Isolate`, which rolls each one back, and fails it if the same read runs more than 10 times. Replace `Include(&Products.Reviews)` with a query per product, and `TestSearchLoadsReviews` fails.

## Tests

```sh
go test ./...                              # SQLite
DATABASE=mysql DSN='...' go test ./...     # any of the others
```

The tables come from `EnsureCreated`, which suits a demo. A real project keeps migrations: the [blog](../blog/) example does, on MySQL.
