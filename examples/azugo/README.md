# playground

An [azugo](https://azugo.io) web service on ant v0.11.1, in two roles:

- **The base configuration** for a new service: settings read once in `config.go`, one `ant.Open` in `app.go`, a migrate command, a UUID key on every model through one embedded struct, and errors turned into status codes in one place.
- **A playground** for business logic that real services meet, some of it odd. Each case has a test that shows what ant does with it: what it allows, what it refuses, and what each approach costs.

The domain is a small project tracker: users own projects, projects hold tasks, and users join projects as members.

## Run it

It needs PostgreSQL. The ant repository's `make db-up DATABASES=postgres` starts one on port 15432, with user and password `ant`.

```sh
docker exec ant-postgres-1 psql -U ant -d postgres -c 'CREATE DATABASE playground'
export DATABASE_URL='postgres://ant:ant@127.0.0.1:15432/playground?sslmode=disable'
go run ./cmd/migrate up

POSTGRES_HOST=127.0.0.1 POSTGRES_PORT=15432 POSTGRES_USER=ant POSTGRES_PASSWORD=ant \
POSTGRES_DB=playground SERVER_URLS=http://127.0.0.1:3000/ go run ./cmd/server
```

Every setting is in `.env.example`. A variable already set wins over the `.env` file.

The tests build their own schema from the migrations, one per test:

```sh
TEST_DATABASE_URL="$DATABASE_URL" go test ./...
```

Without `TEST_DATABASE_URL` they skip.

## Requests to try

```sh
curl -X POST localhost:3000/users -d '{"name":"Ann","email":" Ann@Example.com"}'
# 201 {"id":"01a21fbd-...","createdAt":"...","updatedAt":"...","name":"Ann","email":"ann@example.com"}

curl -X POST localhost:3000/users -d '{"email":"nope"}'
# 422 {"errors":{"email":"must be an email address","name":"is required"}}

curl -X POST localhost:3000/users -d '{"name":"Ann 2","email":"ann@example.COM"}'
# 409 {"error":"email ann@example.com: conflict"}

curl 'localhost:3000/users?page=1&size=20'
# 200 {"items":[...],"total":1,"number":1,"size":20}

curl -X POST localhost:3000/users/$USER/projects -d '{"name":"Launch"}'
curl -X POST localhost:3000/projects/$PROJECT/tasks -d '{"title":"Brief","dueAt":"2026-12-01T09:00:00Z"}'
curl -X POST localhost:3000/projects/$PROJECT/tasks -d '{"title":"Someday"}'
curl "localhost:3000/projects/$PROJECT/agenda?size=20"
# 200 {"items":[{"title":"Brief",...},{"title":"Someday","dueAt":null,...}],"next":""}

curl -X PATCH localhost:3000/tasks/$TASK -d '{"title":"Brief v2","version":1}'
# 200, and the version is now 2. The same request again:
# 409 {"error":"task ... changed since version 1: conflict"}

curl -X POST localhost:3000/projects/$PROJECT/done -d '{"title":"Kickoff call"}'
curl -X POST localhost:3000/projects/$PROJECT/members
# 200 {"added":1}, then {"added":0} on the next call
curl -X DELETE localhost:3000/projects/$PROJECT/done
# 200 {"deleted":1}
```

## What is where

| Path | Holds |
| --- | --- |
| `config.go` | Every setting, read from the environment and `.env`, and the DSN built from them |
| `app.go` | The azugo app, `ant.Open`, and closing the pool on stop |
| `models/` | `Base`, the models, and `DB`, the database struct |
| `services/` | The business logic, which knows nothing about HTTP, and its tests |
| `router/` | Routes, and `errors.go`, which turns errors into status codes |
| `migrations/` | The history `migrate diff` wrote, embedded in the binaries |
| `cmd/server`, `cmd/migrate` | The two programs |

## The configuration

- **One `ant.Open`, in `app.go`.** It takes `postgres.Dialect` and the DSN from `config.go`, and the program imports the driver, `pgx/v5/stdlib`. The database from `Open` doesn't track entities, so it is shared by every request. `ant.WithTracking(false)` says so, though it is the default. A service that saves through `SaveChanges` takes a session, `ant.Session(db)`, for that one unit of work.
- **Two settings for one database.** The server builds its DSN from `POSTGRES_*`, and `cmd/migrate` reads `DATABASE_URL`. Keep them pointing at the same database. `migrate.Config.DSN` would let the migrate command use the server's config instead, at the cost of loading it there.
- **Migrations are embedded.** `migrations.Files` is passed to `migrate.Main` as `Embedded`, so a deployed migrate binary carries its SQL, and the tests run the same files.

## The playground

Each case names the test that shows it, in `services/services_test.go`.

### A UUID key on every model, from one struct

`models.Base` holds `ID uuid.UUID`, `CreatedAt` and `UpdatedAt`, and a `Configure` that says the key is made by `ids.UUIDv7[uuid.UUID]`. ant runs it on every model that embeds `Base`, so no model says anything about its key. The column is `uuid`, 16 bytes, and version 7 keys sort by time, so new rows land at the end of the index. (`TestBaseKey`)

- **Allowed:** `Insert`, `InsertMany`, `SaveChanges` and `Upsert` all fill a zero key. A model with a `Configure` of its own keeps it: that one runs after Base's.
- **Drawback:** `InsertFrom` copies rows inside the database, where no Go runs, so it has to map the key to an expression, as `AddEveryone` does with `gen_random_uuid()`. Forget it, and ant refuses the insert and says what to map.
- **The alternative:** a database default on every model, `b.Column(&Users.ID).Default("gen_random_uuid()")`, with no generator. But `gen_random_uuid()` is version 4, random across the index, and the keys are known only once the rows are written.

### Validation errors for a client

`CreateUser` returns ant's error as it is. The router's `fail` answers 422 with every failed field, by the field's JSON name. (`TestValidationErrors`)

- **Allowed:** ant joins one `*ant.ValidationError` per failing field with `errors.Join`, so the client gets every field at once. `services.FieldErrors` walks the joins, and any `%w` wrapped around them. `errors.Is(err, validate.ErrRequired)` still works.
- **Refused:** a type assertion, `err.(*ant.ValidationError)`, never matches, even for one failed field. `errors.As` finds the first.
- **Allowed:** `ValidationError.Field` is the field's JSON name, `email`, so the router answers with it as it is.
- **Drawback:** a `Validate` method's error isn't a `ValidationError`, so it would be a 500 here. Return your own error type from one and map it too.

### Rules run before hooks

Field rules run before `Validate` and `BeforeInsert`. `User.BeforeInsert` trims and lowers the email, but `validate.Email` has already refused `" ann@example.com"` by then. So `CreateUser` normalizes the input before the write, and the hook only covers writes that come another way, such as a session's `SaveChanges`. (`TestCreateUser`)

### A unique email, by the index

PostgreSQL's unique index compares text by case, so `Ann@example.com` and `ann@example.com` are both accepted unless the email is stored in one case. `CreateUser` inserts and turns a violation of `users_email_key`, by `ant.ConstraintName`, into `ErrConflict`, 409. A second unique column would not be reported as a taken email. (`TestCreateUser`)

- **Drawback of the other way:** `FirstOrCreate`, or a lookup before the insert, races. Two requests both find no user and both insert, and only the index stops the second. Let the index decide.

### Bulk inserts check the rules

`ImportUsers` uses `InsertMany`, one statement per thousand rows. It runs the model's field rules on every row before it sends the first statement. (`TestImportChecksRules`)

- **Refused:** one bad email refuses the whole import, with an error that names the row and the field. For a backfill of rows you can't fix, `ant.WithoutValidation(ctx)` skips the rules.
- **Drawback:** it runs no hooks, so `ImportUsers` lowers the emails itself.

### A field the database fills

`Task.Status` has `default='open'` and the rule `OneOf(open, done)`. (`TestDefaultField`)

- **Allowed:** an insert that leaves `Status` empty skips its rule, sends no value, and reads back `open`.
- **Refused:** an update writes what the struct holds, so emptying `Status` fails the rule there: 422 `{"errors":{"status":"must be one of [open done]"}}`.

### A relation that stamps what it scopes

`Project.DoneTasks` is `Tasks` where `status = 'done'`. `LogDone` appends a task to it, and the save writes `status = 'done'`, since the scope is an `Eq`. (`TestScopedRelation`)

- **Allowed:** an `Eq` scope gives its value to a row added through the relation, so the row lands inside it.
- **Drawback:** appending needs the relation loaded, so `LogDone` reads every done task of the project to add one. An `Insert` of a `Task` with `Status: done` writes the same row in one statement. A scope that isn't an `Eq`, such as `Ne` or `In`, only filters, and stamps nothing.

### An agenda with undated tasks last

`Agenda` pages tasks by `due_at`, soonest first, with a cursor, `After`. `DueAt` is a `*time.Time`, so it can be NULL. (`TestAgenda`)

- **Allowed:** ordered with `NullsLast`, the cursor seeks past the dated tasks into the undated ones, which come last in key order. Every page costs the same however deep it goes.
- **Refused:** without `NullsFirst` or `NullsLast`, `After` returns `ant.ErrCursor` before reading a row, because the databases put NULLs in different places. A cursor the client edits is `ant.ErrCursor` too, 400 here.

### Two tabs editing one task

`Task.Version` is tagged `version`. `UpdateTask` sets it to the version the client read before saving, so the `UPDATE` matches only that version. (`TestStaleUpdate`)

- **Refused:** the second of two edits made to version 1 matches no row, and returns `ant.ErrConcurrency`, a 409. The first edit is kept.
- **Drawback:** the client has to send back the version it read, and read the task again after a 409.

### Everyone on a project, in one statement

`AddEveryone` is one `INSERT ... SELECT` from users, through `InsertFrom` with `ant.WithConflict(... DoNothing())`, so running it again adds only the users who aren't members yet. (`TestAddEveryone`)

- **Allowed:** the conflict clause skips existing pairs in the same statement, where a `NotExists` filter could still race another insert into a unique violation.
- **Drawback:** `InsertFrom` writes only the columns the projection maps, and runs no hooks. So `AddEveryone` maps the key to `gen_random_uuid()` and the timestamps to `now()`, and `Role` has a column default. A NOT NULL column with neither fails the whole statement. The keys it makes are version 4.

### Reading a task after a bulk delete

`ClearDone` deletes a project's done tasks with one `DELETE`. A bulk delete doesn't know which rows it removed, so a session that tracked one of them reads its row again on the next `Find`, and gets `ant.ErrNotFound`, not the copy it held. (`TestFindAfterBulkDelete`)

- **Drawback:** that `Find` costs a query it would otherwise skip. A delete through `ant.Raw`, or through another context, isn't seen at all.

### Pages as JSON

`ant.Page` and `ant.CursorPage` encode with camelCase keys, as `Base` does, so the handlers return them as they are. The models tag their own fields to match. (`TestUserPage`)

- **Drawback:** the page's shape is ant's. For other keys, such as `perPage`, or the page count, copy it into a response type of your own.
