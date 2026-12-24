# Findings

What building this example showed about connecting a second data library to Laravel Go and about ant. It began on go.laravel.com v0.2.0 and ant v0.6.0, which the file and line references are to, and now runs on v0.4.0 and v0.11.0. Each item says where in the code it comes from. Nothing in either library was changed; the suggestions are only suggestions.

## Laravel Go

### 1. A second library can join `db.Transaction`, through its methods

A transaction keeps its `*sql.Tx` in an unexported field (`db/tx.go:244`), so a library that needs one cannot join it. At first ant was such a library, and what it wrote inside `db.Transaction` committed even when the transaction rolled back.

ant v0.9.0 closed this from its side with `ant.UseExecutor`, which takes any value with `ExecContext` and `QueryContext`. `db.From(ctx)` has both (`db/db.go:622` and `:677`), so `antlaravel.DB(ctx)` inside a `db.Transaction` runs in it, and keeps Laravel's lock, query listener and log. `TestAntJoinsLaravelTransactions` in `tests/feature/demos_test.go` writes with both libraries and rolls both back.

Savepoints need care. Laravel sets `StatementSavepoints: true` under test, which puts each statement of the outermost transaction in a savepoint. Since v0.4.0 it releases the previous one before the next statement, and on PostgreSQL that destroys every savepoint opened after it, ant's included. So `antlaravel/transaction.go` turns each savepoint ant asks for into a nested Laravel transaction (`Begin`, `Commit`, `Rollback`). `TestAntSavepointsInLaravelTransactions` covers it. While ant has one open, a Laravel query on the outer transaction returns `db.ErrSavepointOpen`, as inside any nested `db.Transaction`. A library that sends `SAVEPOINT` as a plain statement through `*db.DB` breaks in tests only, which is hard to diagnose, so Laravel's docs could mention it.

What remains is that ant cannot see Laravel's transaction end. Its observers, which wait for a commit, don't run, and after a rollback the session still takes what it saved as saved. Laravel v0.4.0 has `db.ObserveTransaction`, which reports the outcome to another goroutine, but ant has no way to take that outcome yet.

### 2. Test isolation reaches a second library too

`RefreshDatabase` wraps each test in a transaction and rolls it back. Since item 1, what ant writes in a test is in that transaction, so `tests.NewSeeded` (`tests/ant.go`) inserts its rows through `antlaravel.DB` and cleans nothing up.

### 3. `timestamptz` comes back in the local time zone (a bug, we think)

`docs/database.md:561` says Laravel reads times back in UTC. The PostgreSQL driver registers its UTC codec for `TimestampOID` only (`db/postgres/postgres.go:63`), not `TimestamptzOID`, so a `timestamptz` column is read in the process's local zone. We saw it on a machine set to EET (+02:00): the model side renders `created_at` with `+02:00` and ant with `Z`. Same instant, different JSON. Laravel's own `Timestamps()` columns are `timestamp(6) without time zone`, which is why this only shows up next to a library that writes `timestamptz`.

### 4. A package cannot get the database when it starts

`Package.Register` gets a `*laravel.Registrar` and no database handle, and `services.New` cannot return an error. So `antlaravel` checks the models in `Register` (`ant.SchemaOf` needs no connection) and wraps the pool lazily, on the first request. A boot hook that receives the opened `*db.DB` and can fail would let a package do this once, at startup.

### 5. No hook to translate another library's errors

`db.FailureOf` and `db.IsUniqueViolation` only recognize Laravel's own `*db.QueryError` (`db/db.go:874`), so ant's errors need their own mapping. The `web.Errors.Render` hook cannot do that job. A response built there with `web.Fail` fails in `finish` and Laravel falls back to its default page, and whether to report the error is decided from `web.StatusOf` before `Render` runs, so an unmapped ant error is logged as a 500 either way. `antlaravel.Fail` and `HTTPError` map at the call site instead: not found is 404, a bad page is 422, a concurrency conflict or a unique or foreign key violation is 409. A hook that classifies an error into a status before reporting would let a package register this once.

### 6. Statements on `Pool()` are invisible to Laravel's tooling

`Pool()` is documented as the escape hatch for other libraries (`db/db.go:450`), and statements on it skip the query listener, the debug log and tracing. In this example, `tests.RecordSQL` has to record both sides separately: `options.QueryListener` for Laravel, `ant.WithInterceptor` for ant. Inside a transaction, item 1's route goes through the listener. Outside one, ant still runs on the pool, so that reads stream.

### 7. Read replicas are out of reach

`Pool()` returns the writer. A library on `Pool()` cannot use the replicas Laravel is configured with.

### 8. Commands cannot pass flags through

Laravel's console parses flags before `Run`, so `antlaravel` exposes only the two ant commands that need none: `laravel ant:diff <name>` and `laravel ant:check`. ant's other `migrate` subcommands take flags.

### 9. What worked well

- `Package` and `Registrar`: services, commands and migrations from one place in `bootstrap/app.go`.
- `laravel.ServicesOf` and `laravel.OnceFor`: one ant session per request, job attempt or command, keyed by pool, with no middleware.
- `pagination.New` takes a foreign result, so the ant side answers with Laravel's paginator and its links. `TestBothSidesAnswerWithTheSameJSON` compares the two answers, and only the time zone in item 3 differs.
- `laraveltest.OptionFunc` made it easy to swap the package and add a listener in a test.
- `rule.Field(&f.Title)` already names fields with pointers in validation, which is the same idea as ant's `&models.Posts.Title`.
- Both are forward-only on migrations, and both name tables and columns the same way, so one struct serves both libraries.

## ant

### 1. `UseTx` takes a concrete `*sql.Tx` (closed in v0.9.0)

`ant.UseTx` needs the `*sql.Tx`, which Laravel does not hand out. `ant.UseExecutor` takes the two methods ant needs instead. See Laravel item 1.

### 2. `migrate.FS` ignores `Config.Parse` and `Config.Name`

`migrate.FS` hardcodes `parseFile` (`migrate/source.go:52`), so a source read from an `embed.FS` cannot use custom file names. The bridge needs `migrate.Timestamped` names for that reason.

### 3. Migration directives are unexported

A bridge cannot read `-- ant:` directives (no transaction, replaces), so `antlaravel.Migrations` refuses any file that has one rather than run it wrongly.

### 4. CLI messages assume ant's own runner

Run through `migrate.Run` inside another tool, `diff` and `check` still print "apply it with: up" and "Run diff to write them", which name ant's commands, not `laravel migrate` or `laravel ant:diff`.

### 5. antvet has no tagged release

`go install .../antvet@latest` resolves to a pseudo-version from `main`.

### 6. `ErrNotFound` does not match `sql.ErrNoRows`

Code written for `database/sql`, Laravel's included, checks `errors.Is(err, sql.ErrNoRows)`. Matching it too is optional, and the owner's call.

### 7. Mixed timestamp types in one database

ant generates `timestamptz`, and Laravel's `Timestamps()` makes `timestamp(6) without time zone`. An app using both ends up with both kinds of column. It works, and it is how Laravel item 3 surfaced.

## Untested

- Any database other than PostgreSQL: the committed migration files are for PostgreSQL.
