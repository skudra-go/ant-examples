# Laravel Go with ant

A small Laravel Go app (go.laravel.com v0.2.0, made with `laravel new --go`) that serves the same posts API twice: once with Laravel's own `model` package and once with [ant](https://github.com/skudra-go/ant) v0.6.0, a typed ORM for Go. Both sides share one database, one set of model structs, Laravel's validation and Laravel's paginator, and they answer with the same JSON.

This is a proof of concept written for the Laravel Go team. It is not a request to replace `model` with ant. ant borrowed ideas from Laravel, and we wanted to see how cleanly a second data library can sit inside a Laravel Go app, what that looks like to the person writing handlers, and what is still missing. [FINDINGS.md](FINDINGS.md) lists what we found on both sides, with file and line references.

## The two handlers

`handlers/withmodel/posts.go` and `handlers/withant/posts.go` hold the same five actions. Here is the list action from each.

With `model`:

```go
posts, err := model.Query[models.Post]().
	WhereGe("votes", filters.MinVotes).
	With("user").
	WithQuery("comments", byID).
	OrderByDesc("votes").
	OrderBy("id").
	Paginate(r, r.Page(postinput.PerPage))
if err != nil {
	return web.Fail(err)
}

return web.JSON(posts)
```

With ant:

```go
page := r.Page(postinput.PerPage)

posts, err := antlaravel.DB[models.AppDB](r).Posts.
	Where(ant.Gte(&models.Posts.Votes, filters.MinVotes)).
	IncludeOne(&models.Posts.User).
	Include(&models.Posts.Comments, byID).
	OrderByDesc(&models.Posts.Votes).
	ThenBy(&models.Posts.ID).
	NoTracking().
	Page(r, page.Number, page.Size)
if err != nil {
	return antlaravel.Fail(err)
}

return web.JSON(pagination.New(posts.Items, int(posts.Total), page))
```

Changing a post's title. With `model`:

```go
post, err := model.FromRoute[models.Post](r, "post")
// ...
if err := model.Update(r, &post, db.Values{"title": input.Title}); err != nil {
	return web.Fail(err)
}
```

With ant, the request's session remembers what it loaded, and `SaveChanges` writes what changed:

```go
db := antlaravel.DB[models.AppDB](r)

post, err := antlaravel.FromRoute(r, db.Posts.Query(), "post")
// ...
post.Title = input.Title

if err := db.SaveChanges(r); err != nil {
	return antlaravel.Fail(err)
}
```

The model file is 105 lines and the ant file is 120. ant's names are a little longer (`&models.Posts.Votes` instead of `"votes"`), and delete takes two calls (`ant.Remove`, then `SaveChanges`) where `model.Delete` takes one.

## What differs

### A misspelled column

`typo/typo.go` misspells `votes` and `comments` on both sides. It builds only with `-tags typo`, so the rest of the app is unaffected.

With `model` it compiles, and panics when it runs:

```
model: Post has no column "vots": its columns are id, user_id, title, body, votes, created_at, updated_at
model: Post has no relationship "coments": its relationships are user, comments
```

With ant it does not build:

```
typo/typo.go:26:31: models.Posts.Vots undefined (type *models.Post has no field or method Vots)
typo/typo.go:27:25: models.Posts.Coments undefined (type *models.Post has no field or method Coments)
```

Laravel's panic messages are very good. The difference is when you see them: in a test or in production, or in the editor before you save. Laravel's validation already works this way, `rule.Field(&f.Title, ...)`, and ant applies the same idea to queries.

### What an update writes

Changing only the title, recorded by `TestPartialUpdateSQL`:

| Call | SQL |
|---|---|
| `model.Update(r, &post, db.Values{"title": ...})` | `update "posts" set "title" = $1, "updated_at" = $2 where "id" = $3 returning "title", "updated_at"` |
| `model.Save(r, &post)` | `update "posts" set "body" = $1, "title" = $2, "updated_at" = $3, "user_id" = $4, "votes" = $5 where "id" = $6 returning *` |
| ant `SaveChanges` | `UPDATE "posts" SET "title" = $1, "updated_at" = $2 WHERE "posts"."id" = $3` |

`model.Update` is targeted too, and it is what Laravel's docs recommend for this. The difference is how you say which columns: with `model` you name them in a `db.Values` map, as strings, or you call `Save` and write every column. With ant you assign the fields, and the session compares them with what it loaded.

### Eager loading

`TestEagerLoadingQueryCount` lists one page of posts with their authors and comments. Each side sends 4 queries: a count, the page, the users with `IN`, and the comments with `IN`. Laravel inlines `limit 15` and selects `posts.*`. ant binds the limit and offset as parameters and lists each column.

### Migrations

Laravel's migrations are written by hand with the schema builder. ant writes them from the structs: `laravel ant:diff create_posts_and_comments` compared `models.AppDB` with the last snapshot and wrote `database/ant/versions/20261206025548_create_posts_and_comments.up.sql`, plain SQL to review and commit. `laravel ant:check` fails in CI if a struct changed with no migration.

The adapter turns those files into Laravel migrations, so `laravel migrate` runs them in order with the scaffold's own, and `migrate:status` lists them:

```
2026_12_06_025548_create_posts_and_comments
```

The `users` table stays Laravel's: `models/ant.go` excludes it from ant's migrations, and ant's foreign keys still point at it.

### One struct for both

`models/post.go` is the only `Post`. Laravel reads its `model` tags, and ant reads none of them. Both libraries name tables and columns the same way, and they agree on relations (`*User` for belongs-to, `[]Comment` for has-many). ant's extras, the index on `votes` and cascading deletes, live in `models/ant.go`.

## How the adapter works

`antlaravel/` is about 210 lines of code.

- It is a Laravel `Package`, installed in `bootstrap/app.go` with `antlaravel.New[models.AppDB](antpostgres.Dialect, antfiles.Files)`. `Register` checks the models (a model ant cannot map stops the app at startup) and adds the commands and migrations.
- ant runs on Laravel's own connection pool, `db.From(ctx).Pool()`, through `ant.Wrap`. There is one ant root per pool, so `db.Connection` picks the pool as usual, and it is never closed, because closing it would close Laravel's pool.
- `antlaravel.DB[models.AppDB](ctx)` returns one ant session per request, job attempt or command, memoized with `laravel.OnceFor`. No middleware is needed.
- `antlaravel.FromRoute` is route model binding for integer keys, and it keeps the query's includes. `antlaravel.Fail` and `HTTPError` give ant's errors the statuses Laravel users expect: 404 for not found, 422 for a bad page, and 409 for a concurrency conflict or a unique or foreign key violation.
- `antlaravel.Migrations` bridges ant's migration files into `db.Migration`s, and `ant:diff` and `ant:check` are Laravel commands.

## The gaps

- ant cannot join a `db.Transaction`. Laravel keeps the transaction's `*sql.Tx` unexported, so an ant write inside one commits on its own, even if the transaction rolls back. `TestAntDoesNotJoinLaravelTransactions` shows it. This is the gap that matters most; FINDINGS.md has two ways to close it.
- For the same reason, `RefreshDatabase`'s rollback does not undo ant's writes, so the tests clean up ant's fixtures by hand (`tests/ant.go`).
- ant's migrations are PostgreSQL only. Queries and writes work on MySQL, MariaDB, SQLite and SQL Server too, but this example uses PostgreSQL.
- The two libraries think differently. `model` is active record: you save or update a model. ant is a unit of work: a session tracks what it loaded and `SaveChanges` writes it. Teams would have to learn both, and an app that mixes them needs a rule for which one writes what.
- Laravel reads `timestamptz` columns in the local time zone (a bug, we think: FINDINGS.md, Laravel item 3). ant's are `timestamptz` and Laravel's `Timestamps()` columns are not, so the same instant can render as `+02:00` from one side and `Z` from the other.
- Statements ant sends on the pool skip Laravel's query listener, debug log and tracing.
- Both libraries are before 1.0, and either API can change.

## What Laravel Go would need

In order of how much it would help:

1. A way for another library to run inside the current transaction, ideally by accepting `db.From(ctx)` as an executor (it already has `ExecContext` and `QueryContext`), which also fixes test isolation and the listener blind spot.
2. A `timestamptz` fix in the PostgreSQL driver.
3. A boot hook that gives a package the opened database and can return an error.
4. A hook to classify another library's errors into statuses before they are reported.

## How realistic this is

Readable, yes. A Laravel developer can read the ant handlers without knowing ant: they are the same shape, about the same length, and the validation, pagination and responses are Laravel's. The adapter is small and uses only public Laravel APIs, with no reflection, `unsafe` or forks.

Production-ready, not yet. Without transaction sharing, any handler that writes through both libraries can leave half its work behind, and tests that write through ant need their own cleanup. Those two are the real blockers, and both depend on the hook in "What Laravel Go would need". Most of the remaining gaps are small: one is a driver bug, two are hooks.

On effort: closing the transaction gap looks like a small change in either library once the shape is agreed, though we have not tried it. After that, a supported integration would mostly be the adapter here plus documentation.

## Run it

You need Go 1.27 and Docker.

```sh
make up        # PostgreSQL on 127.0.0.1:55443, and .env the first time
make migrate   # Laravel's migrations and ant's, in one history
make serve     # go run . : the app on http://localhost:8000
```

`laravel migrate` and `go run . migrate` are the same command, so the Laravel CLI is optional.

Then, in another terminal:

```sh
curl -H 'Accept: application/json' 'localhost:8000/api/model/posts?min_votes=0'
curl -H 'Accept: application/json' 'localhost:8000/api/ant/posts?min_votes=0'
```

The routes are `GET`, `POST /api/{model,ant}/posts` and `GET`, `PATCH`, `DELETE /api/{model,ant}/posts/{post}`.

```sh
make test   # go test ./... : both sides, the demonstrations and the adapter
make typo   # shows the build failing on ant's two misspellings only
make vet    # go vet with antvet, ant's analyzer
```

## Where things are

| Path | What |
|---|---|
| `models/` | `Post` and `Comment`, shared, and `ant.go`: ant's database type and configuration |
| `antlaravel/` | the adapter |
| `handlers/withmodel/`, `handlers/withant/` | the same API twice |
| `handlers/postinput/` | Laravel validation, shared |
| `database/ant/` | ant's migrations, written by `laravel ant:diff` |
| `tests/feature/posts_test.go` | each action, on both sides |
| `tests/feature/demos_test.go` | the comparisons in this README |
| `typo/` | the misspelled queries |
| `FINDINGS.md` | what we found, with file and line references |

The rest is the stock `laravel new --go` scaffold. Laravel Go is MIT licensed; see `LICENSE.md`.
