# ant starter

A small JSON API on [ant](https://antorm.dev) and PostgreSQL, laid out the way a real service grows: models, a migrate command with a first migration, a `net/http` server with a session per request, tests that roll back, a Dockerfile and a Makefile. It is plain Go with no code generation, so it is yours from the first minute.

Start a project from it with [gonew](https://go.dev/blog/gonew), giving your own module path:

```sh
go run golang.org/x/tools/cmd/gonew@latest github.com/skudra-go/ant-examples/starter example.com/myapp
cd myapp
docker compose up -d --wait   # PostgreSQL on 127.0.0.1:15432
make migrate                  # apply migrations/versions/0001_init.up.sql
make test
make run                      # the API on :8080
```

It needs Go 1.27 and Docker. If port 15432 is taken, pick another for both: `DB_PORT=15433 docker compose up -d --wait`, then `DB_PORT=15433 make migrate`. Set `DATABASE_URL` to use a PostgreSQL you already run.

## Try it

```sh
curl -s localhost:8080/healthz
curl -s -X POST localhost:8080/users -d '{"name": "Ada", "email": "ada@example.com"}'
curl -s -X POST localhost:8080/users/1/posts -d '{"title": "Hello, ant"}'
curl -s -X PATCH localhost:8080/posts/1 -d '{"published": true}'
curl -s -X PUT localhost:8080/users/1 -d '{"name": "Ada L", "email": "ada@example.com"}'
curl -s localhost:8080/users/1
curl -s 'localhost:8080/users?page=1&size=20&sort=-createdAt'
```

| Request | Answers |
| --- | --- |
| `GET /healthz` | 200 while the database answers a ping, 503 when it does not |
| `POST /users` | 201 with the user; 422 naming each invalid field; 409 for an email already taken |
| `GET /users` | a page: `{"items": [...], "total": 1, "number": 1, "size": 20}`; 400 for a page below 1 or an unknown sort |
| `GET /users/{id}` | the user with their posts, in two queries; 404 if there is none |
| `PUT /users/{id}` | replaces the name and the email, both of them, with `Users.Update`; 404, 409 and 422 as above |
| `POST /users/{id}/posts` | 201 with the post; 404 for a user that is not there |
| `PATCH /posts/{id}` | changes `title` or `published`, writing only the columns that changed |

## Where things are

```text
.
├── cmd/
│   ├── server/main.go       one ant.Open, the HTTP server, graceful shutdown
│   └── migrate/main.go      ant's migrate CLI, on the models below
├── internal/
│   ├── models/models.go     the tables: User, Post, the DB type and the probes
│   └── httpapi/
│       ├── server.go        routes, the health check, request decoding
│       ├── session.go       WithSession: a session per request
│       ├── errors.go        one place that turns errors into statuses
│       ├── users.go
│       ├── posts.go
│       └── httpapi_test.go  a test per handler, each in a transaction that rolls back
├── migrations/
│   ├── migrations.go        embeds versions/ into both binaries
│   └── versions/            the SQL files and the snapshot that diff writes
├── docker/initdb.sql        creates app_test, the tests' database
├── Dockerfile
├── docker-compose.yml
└── Makefile
```

- `cmd/server` opens the database once and closes it after the server stops. That context does not track changes, so it is safe to share.
- `httpapi.WithSession` gives each request `ant.Session(db)`, so a handler can load a struct, change it and call `SaveChanges`, which writes only what changed in one transaction. A session serves one request at a time and needs no closing.
- A `PUT` that holds the whole row needs no load and no `SaveChanges`: `Users.Update(ctx, user)` writes every column to the row with that key. `PATCH /posts/{id}` loads the post instead, since the body leaves fields out.
- Handlers decode bodies into structs of the fields a client may set, never into a model, so a body cannot choose a key or a timestamp.
- `writeError` answers failed field rules with a 422 that names each field, and everything else by `ant.KindOf`: not found 404, a unique or foreign key violation 409, a deadlock or an unreachable database 503, the rest a 500 that is logged without values.

## Change the schema

The structs in `internal/models` are the source of truth. Change one, then:

```sh
make diff name=add_due_date   # writes migrations/versions/0002_add_due_date.up.sql
make migrate
```

Review the SQL before you apply it, and commit it with the change to the model. There are no down migrations: undo a change with a new one. `make check` fails when a model changed with no migration, for CI. `go run ./cmd/migrate` lists the other commands.

## Tests

`make test` runs against the database in `TEST_DATABASE_URL`, which the Makefile points at `app_test`, a second database that docker-compose creates beside `app`, so the tests never meet the rows `make run` made. `TestMain` applies the migrations once, so a broken migration fails a test, and `anttest.Isolate` puts each test in a transaction that rolls back. Without a database the tests skip; a skipped test is not a passing one.

## Deploy

```sh
docker compose --profile app up --build
```

This builds the image, runs `/app/migrate up`, then serves the API on port 8080 (`APP_PORT` moves it). Both binaries embed the migrations, so the image is the two programs and nothing else. Run `migrate up` before each new version of the server starts, as the `migrate` service does here.

## Next

- [Build an app](https://antorm.dev/app): the reasons behind this layout, and [the same middleware](https://antorm.dev/app/routers) for chi, Gin, Echo and Fiber.
- [The docs](https://antorm.dev): queries, relations, transactions and migrations.
- [More examples](https://github.com/skudra-go/ant-examples).
