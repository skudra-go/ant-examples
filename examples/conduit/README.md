# Conduit with ant

The [RealWorld](https://github.com/gothinkster/realworld) "Conduit" API (users, profiles, articles, comments, favorites, tags and a feed), written on Go's `net/http` and [ant](https://github.com/skudra-go/ant) v0.11.1, a typed ORM for Go. It is a small but complete service, and its point is to show where each ant feature goes in a real application: the models, the migrations, the session per request, the transaction around two writes, soft deletes, optimistic concurrency, and the tests.

The spec is [RealWorld's OpenAPI file](https://github.com/gothinkster/realworld/blob/main/specs/api/openapi.yml). `make spec` runs the project's official Hurl tests against this server. The code is written from the spec and from ant's docs.

## Run it

You need Go 1.27 and Docker.

```sh
make up      # PostgreSQL 17 on 127.0.0.1:15444, user, password and database "conduit"
make run     # the API on :8080; it applies the migrations on start
make test    # the handler tests, against that PostgreSQL
make spec    # the official RealWorld Hurl tests, against a server it starts and stops
make down    # stops PostgreSQL
```

`make test` skips every test, and says why, when PostgreSQL is not reachable. It reads the DSN from `CONDUIT_TEST_DSN`, which defaults to the compose database. Each test runs in a transaction that rolls back, so tests share the database and leave nothing in it.

`make spec` downloads the Hurl files from `gothinkster/realworld` at a pinned commit (see `scripts/spec.sh`) into `spec/`, which git ignores. The files are not copied into this repository. It uses `hurl` if it is installed, and the `ghcr.io/orange-opensource/hurl` image otherwise. The image reaches the server through `--network host`, which Docker Desktop on Windows and macOS does not route to your machine, so install `hurl` there. At the pinned commit all 13 files pass.

The server reads `ADDR` (default `:8080`), `DATABASE_URL`, `CONDUIT_JWT_SECRET` and `LOG_LEVEL` (`debug` logs every SQL statement). Try it:

```sh
curl -s localhost:8080/api/users -d '{"user":{"username":"ann","email":"ann@test.com","password":"password123"}}'
```

## Where each ant feature lives

| Feature | Where |
| --- | --- |
| Models are plain structs, `ant.Base`, nullable `*string` columns | [`internal/models/user.go`](internal/models/user.go) |
| The database type with one `ant.Table` per model, and the probes (`&models.Articles.Slug`) | [`internal/models/models.go`](internal/models/models.go) |
| A model without `ant.Base` | [`internal/models/tag.go`](internal/models/tag.go) |
| `Configure`: keys, a partial unique index, a sensitive column | [`internal/models/article.go`](internal/models/article.go), [`user.go`](internal/models/user.go) |
| Many-to-many through a join table (tags, favorites, follows) and `PivotColumns` for a self-reference | [`internal/models/article.go`](internal/models/article.go), [`user.go`](internal/models/user.go) |
| `ant.Link`, `ant.Unlink`, `ant.SyncLinks` | [`profiles.go`](internal/httpapi/profiles.go), [`articles.go`](internal/httpapi/articles.go) |
| Soft delete (`ant.DeletedAt`): hidden by a global filter, restored with `OnlyDeleted` and `Restore` | [`internal/models/article.go`](internal/models/article.go), [`cmd/restore`](cmd/restore/main.go) |
| Optimistic concurrency (`ant:"version"`), the ETag and `If-Match`, `ant.ErrConcurrency` as a 409 | [`articles.go`](internal/httpapi/articles.go) |
| Open once, a session per request | [`internal/database/database.go`](internal/database/database.go), [`middleware.go`](internal/httpapi/middleware.go) |
| Change tracking: assign to the loaded struct, then `SaveChanges` | `updateUser`, `updateArticle` in [`users.go`](internal/httpapi/users.go), [`articles.go`](internal/httpapi/articles.go) |
| `ant.Add` and `ant.Remove` queued for `SaveChanges` | `register`, `createComment`, `deleteComment`, `deleteArticle` |
| A transaction around two writes (`db.Tx`): an article and its tags | `createArticle` in [`articles.go`](internal/httpapi/articles.go) |
| A session joining a transaction with `ant.InTx` | `updateArticle` in [`articles.go`](internal/httpapi/articles.go) |
| `FirstOrCreate`, safe under races on a unique column | `findOrCreateTags` in [`articles.go`](internal/httpapi/articles.go) |
| One query shape for every endpoint: `Include`, `IncludeOne`, computed fields with `With` and `ant.CountRelated`, `NoTracking`, `Scope` | [`queries.go`](internal/httpapi/queries.go) |
| Filtering by a relation with `ant.Has` and `ant.HasOne`, `ant.In` | `listArticles`, `feed` in [`articles.go`](internal/httpapi/articles.go) |
| Offset paging with `Limit`, `Offset` and `Count` (and why not `Page` or `After`) | [`queries.go`](internal/httpapi/queries.go) |
| `ant.Pluck` | [`tags.go`](internal/httpapi/tags.go) |
| Input validation with the `validate` package, mapped to the spec's 422 | [`validation.go`](internal/httpapi/validation.go), `validate` in each input struct |
| One function from error to status: `ant.KindOf`, `errors.Is(err, ant.ErrNotFound)`, `ant.IsUniqueViolation` | [`errors.go`](internal/httpapi/errors.go) |
| Structured logging through an `ant.Interceptor` | [`internal/database/interceptor.go`](internal/database/interceptor.go) |
| Migrations: `migrate diff`, plain SQL files embedded with `embed.FS`, applied on start with `migrate.Up` | [`cmd/migrate`](cmd/migrate/main.go), [`migrations/`](migrations/), [`database.go`](internal/database/database.go) |
| Tests on a real database, one rolled-back transaction each, with `anttest.Isolate` | [`internal/httpapi/main_test.go`](internal/httpapi/main_test.go) |

## Layout

```text
cmd/server        the API: open the database, migrate, serve
cmd/migrate       ant's migration tool for this module
cmd/restore       undoes the soft delete of an article (not a route)
internal/models   structs, probes, the DB type
internal/httpapi  router, middleware, handlers, errors, tests
internal/database ant.Open with this app's options, migrate.Up, the statement log
internal/logging  carries the request's logger in the context
migrations        the SQL files and the schema snapshot
scripts/spec.sh   what make spec runs
```

There is no repository or store layer. Handlers call ant directly and share a few query helpers (`articleQuery`, `following`, `findOrCreateTags`). Each of them is used by several endpoints, which is what earns it a name.

## How it works

**A session per request.** `ant.Open` returns a context that does not track changes, shared by all requests. A middleware takes `ant.Session(db)` for each request and puts it in the request's context. The auth check loads the signed-in user through it, so the user is tracked, and `PUT /api/user` is a matter of assigning to the struct and calling `SaveChanges`, which writes only the columns that changed. A session serves one operation at a time, which is why requests do not share one.

**Input structs, never models.** Bodies decode into input structs of the fields a client may set. `optional[T]` tells an absent field from `null`, because the spec treats them differently: `"bio": null` clears the bio and `"email": null` is a 422. A body decoded into a model could set its ID, its version or its timestamps.

**Deleting is soft.** `Article` has an `ant.DeletedAt` field, so `DELETE /api/articles/{slug}` marks the row. ant hides marked rows from every query, join and relation, so a deleted article is a 404 and its comments with it. The slug's unique index covers live articles only (`WHERE deleted_at IS NULL`), so the slug can be used again. `go run ./cmd/restore <slug>` brings the newest deleted article with that slug back, or says that a live one took the slug since.

**Updates can be conditional.** Every article response has an `ETag`, the row's `version`. An update that sends it back as `If-Match` fails with 409 if someone saved first, because ant adds the version to the `WHERE` of the update. An update without `If-Match` checks the version it loaded, which still catches a write that lands between the read and the save.

**Paging.** The spec's `limit` and `offset` are the contract, so lists use `Limit` and `Offset`, and the feed does too, even though ant's `After` (keyset paging) is cheaper on a long list: a client that sends `offset=40` cannot give a cursor. `limit` defaults to 20 and is capped at 100.

## Migrations

`migrations/versions/0001_init.up.sql` was produced by `go run ./cmd/migrate diff init` from the structs in `internal/models`, and `schema.snapshot.json` next to it is the schema that the next `diff` starts from. After a change to a model:

```sh
make diff name=add_something   # writes migrations/versions/0002_add_something.up.sql
git diff migrations            # read the SQL; it is plain SQL, so edit it if you need to
make test
```

`go run ./cmd/migrate check` fails when a struct changed without a migration, which suits CI. There are no down migrations: undo a change with a new migration. The server runs `migrate.Up` on start with the files embedded in the binary.

## What the spec asks for that this does not do

- `GET /api/tags` lists every tag, including those of deleted articles. The spec does not say.
- A title change gives the article a new slug, as the original RealWorld spec describes, so the old URL becomes a 404.
- Two live articles may share a title. The second gets the slug with `-2`, the next `-3`, and so on; the unique index settles two requests that race for one slug, and the loser gets 409.
- A limit above 100 is lowered to 100, not refused.
- The 404 for an unknown route and the 405 for a wrong method are not the spec's: it defines neither.
- Passwords follow the NIST rules the official tests check: 8 characters or more, no composition rules, and at most 72 bytes, which is all bcrypt reads.
- Tokens are JWTs signed with HS256 that last 72 hours, and there is no refresh or revocation.
- `If-Match` and `ETag`, and `cmd/restore`, are additions the spec does not mention. They do not change any response body.
