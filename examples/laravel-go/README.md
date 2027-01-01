# Laravel Go with ant

A small Laravel Go app (go.laravel.com v0.4.0, made with `laravel new --go`) that serves the same posts API twice: once with Laravel's own `model` package and once with [ant](https://github.com/skudra-go/ant) v0.18.3, a typed ORM for Go. Both sides share one database, one set of model structs, Laravel's validation and Laravel's paginator, and they answer with the same JSON.

This is a proof of concept written for the Laravel Go team. [Laravel Go ORM](https://antorm.dev/blog/laravel-go-orm) tells the story behind it, with both versions side by side.

## The two handlers

`handlers/withmodel/posts.go` and `handlers/withant/posts.go` hold the same five actions. Here is the list action from each.

With `model`:

```go
posts, err := model.Query[models.Post]().
	WhereGe("votes", filters.MinVotes).
	With("user").
	WithWhere("comments", byID).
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

`TestEagerLoadingQueryCount` lists one page of posts with their authors and comments. `model` sends 4 queries: a count, the page, the users and the comments. ant sends 3, because a page that isn't full is the last one and gives the total without a count. On a full page it counts too. Laravel inlines `limit 15` and selects `posts.*`. ant binds the limit and offset as parameters and lists each column.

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

`antlaravel/` is about 300 lines of code.

- It is a Laravel `Package`, installed in `bootstrap/app.go` with `antlaravel.New[models.AppDB](antpostgres.Dialect, antfiles.Files)`. `Register` checks the models (a model ant cannot map stops the app at startup) and adds the commands and migrations.
- ant runs on Laravel's own connection pool, `db.From(ctx).Pool()`, through `ant.Wrap`. There is one ant root per pool, so `db.Connection` picks the pool as usual, and it is never closed, because closing it would close Laravel's pool.
- `antlaravel.DB[models.AppDB](ctx)` returns one ant session per request, job attempt or command, memoized with `laravel.OnceFor`. No middleware is needed. Inside a `db.Transaction` it is the same session, running in that transaction.
- `antlaravel.FromRoute` is route model binding for integer keys, and it keeps the query's includes. `antlaravel.Fail` and `HTTPError` give ant's errors the statuses Laravel users expect: 404 for not found, 422 for a bad page, and 409 for a concurrency conflict or a unique or foreign key violation.
- `antlaravel.Migrations` bridges ant's migration files into `db.Migration`s, and `ant:diff` and `ant:check` are Laravel commands.

## The gaps

- Inside a `db.Transaction`, `antlaravel.DB(ctx)` joins it, through `ant.UseExecutor`, so both libraries' writes commit or roll back together. But ant cannot see Laravel end the transaction: after a rollback, load again what the session saved in it. `TestAntJoinsLaravelTransactions` shows the rollback. ant's own `Tx` inside is a nested Laravel transaction, so Laravel queries in it need to wait until it ends.
- The migration files here are for PostgreSQL. ant writes them for MySQL, MariaDB, SQLite and SQL Server too.
- The two libraries think differently. `model` is active record: you save or update a model. ant is a unit of work: a session tracks what it loaded and `SaveChanges` writes it. Teams would have to learn both, and an app that mixes them needs a rule for which one writes what.
- Laravel reads `timestamptz` columns in the local time zone (a bug, we think: FINDINGS.md, Laravel item 3). ant's are `timestamptz` and Laravel's `Timestamps()` columns are not, so the same instant can render as `+02:00` from one side and `Z` from the other.
- Statements ant sends on the pool skip Laravel's query listener, debug log and tracing.
- Both libraries are before 1.0, and either API can change.

## Run it

You need Go 1.27 and Docker.

```sh
make up        # PostgreSQL on 127.0.0.1:15443, and .env the first time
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
