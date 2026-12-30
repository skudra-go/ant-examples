# gorm-to-ant

A deliberately small HTTP JSON service, written twice: `before/` on GORM and `after/` on ant v0.18.0. Each folder is its own module with tests, and both answer the same three routes with the same JSON:

- `GET /users/{id}/posts?limit=&offset=` lists a user's posts, newest first. Limit defaults to 20 (1 to 100).
- `PUT /users/{id}` replaces the whole user: a field the body leaves out becomes empty.
- `PATCH /users/{id}` changes `name` and `age` from a JSON body. Both are pointers in the request struct, so `"age": 0` means "set it to 0" and a missing `age` means "leave it".

Both run on SQLite with a pure-Go driver, so you need Go 1.27 and nothing else.

## What moved and why

Everything in `after/` is ant: models, queries and the update. The routes, the paging rules and the response structs are the same lines in both folders (`http.go` is byte for byte the same file).

The move does not have to be one commit. `ant.Wrap` puts ant on a `*sql.DB` somebody else opened, and GORM can run on the same pool (`gorm.Open(&sqlite.Dialector{Conn: pool})`). So a real move can go model by model: users on ant while posts stay on GORM, both on one pool, one set of connections and one transaction boundary per request path. [`after/bridge_test.go`](after/bridge_test.go) shows that state: GORM inserts a user, ant reads it and updates its age, GORM reads the result. The code in `after/` is the end of that road, with GORM left only in that test. Its driver import is `github.com/glebarez/go-sqlite`, the one GORM's SQLite driver already brought; once GORM is gone you can swap it for `modernc.org/sqlite` (as the [hello](../hello/) example does) with no other change. Both register the name "sqlite", so a module cannot import both.

## The calls side by side

| | GORM (`before/`) | ant (`after/`) |
| --- | --- | --- |
| Model | `type User struct { ID int64; Name string; Age int; CreatedAt, UpdatedAt time.Time }` | `type User struct { ant.Base; Name string; Age int }` |
| Open | `gorm.Open(sqlite.Open(path), &gorm.Config{})` | `sql.Open(...)`, then `ant.Wrap[AppDB](sqlite.Dialect, pool)` (or `ant.Open`) |
| Schema | `db.AutoMigrate(&User{}, &Post{})` | plain SQL (`tables` in `main.go`); no AutoMigrate |
| Load by key | `db.First(&user, id)` | `session.Users.Find(ctx, id)` |
| Not found | `errors.Is(err, gorm.ErrRecordNotFound)` | `errors.Is(err, ant.ErrNotFound)` |
| Filter | `db.Where("user_id = ?", id)` | `Where(ant.Eq(&Posts.UserID, id))` |
| Order | `.Order("created_at DESC, id DESC")` | `.OrderByDesc(&Posts.CreatedAt).ThenByDesc(&Posts.ID)` |
| Page | `.Limit(n).Offset(m).Find(&posts)` | `.Limit(n).Offset(m).All(ctx)` |
| Write a whole row | `db.Save(&User{ID: id, Name: name, Age: age})`, which inserts it if no row has the key | `db.Users.Update(ctx, user)`, `ant.ErrNotFound` if no row has the key |
| Change some fields | `db.Model(&user).Updates(User{Age: 0})` | `user.Age = 0` then `session.SaveChanges(ctx)` |
| Context | `db.WithContext(ctx)` | `ctx` is an argument of every terminal call |

Column names are strings in GORM and field pointers in ant, so a typo or a wrong value type (`ant.Eq(&Posts.UserID, "7")`) fails to compile.

## Size

Count with `wc -l *.go` in each folder (this includes tests and the shared `http.go`).

| Module | main.go | http.go | tests | total |
| --- | --- | --- | --- | --- |
| `before/` | 213 | 59 | 237 | 509 |
| `after/` | 261 | 59 | 282 | 602 |

## The zero-value bug the move surfaced

The `before/` service has had a quiet bug since day one: `PATCH /users/1` with `{"age": 0}` answers 200 and the age stays what it was. The handler builds `User{Age: 0}` and calls `db.Model(&user).Updates(...)`. GORM skips zero fields of a struct, and it cannot tell "0" from "not given". Nothing fails, and nothing is logged.

- `before/main_test.go`, `TestPatchAgeZeroIsSkippedByGORM`, sends `{"age":0}` and asserts the stored age is still 30. It documents the current behaviour; it is not a recommendation. The next test, `TestUpdatesWithMapWritesZero`, shows GORM's own way around it: update with a map (or `Select`) and the 0 is written. The map costs you the struct's types.
- `after/main_test.go`, `TestPatchAgeZeroIsWrittenByAnt`, sends the same request and asserts the stored age is 0. ant compares the loaded struct with its fields at `SaveChanges` and writes the columns that changed, so a field that became 0 is a change. Zero values are always written; there is no skip rule to remember.

Both tests only claim what they check: the response status and the stored row.

If clients of your service have been sending `"age": 0` and getting a silent no-op, moving to ant changes what they see. Look for that before you ship.

## What Save does to a PUT

A `PUT` builds the user from the request and writes all of it. In GORM that is `Save`, in ant it is `Update`. Both write zero values. `TestPutReplacesTheUser` sends the same two requests to each and finds two differences:

- **The creation time.** The request holds no `CreatedAt`. GORM writes the zero time over the one in the row. ant leaves the column as it is and fills the field in the struct from the row.
- **A user that isn't there.** `PUT /users/99`, an ID no user has, answers 200 with GORM, which has inserted a user. With ant it answers 404 and stores nothing. When you do want an insert or an update, ant has `Upsert`.

## What got worse with ant

- **More explicit session handling.** Changing a loaded entity goes through `ant.Session(db)`, one per request, and it must be the same session that loaded it. (`Insert` and `Update` need none.) GORM's `db` is safe to share and has no equivalent rule to forget. (`antvet` reports a save through the wrong context.)
- **No AutoMigrate.** `before/` creates its tables from the structs in one call. `after/` carries a block of SQL, because this example does not use ant's migration tool on SQLite.
- **Fewer conveniences.** No `Preload("Posts")` by name, no `gorm:"..."` tags (ant refuses them and says what to write instead), and hooks are methods with a different shape. A GORM habit usually has an ant equivalent, but you look it up.
- **An unfamiliar API.** Columns as field pointers, probes (`var Posts = ant.Fields[Post]()`) and `ant.Eq` read oddly the first day for someone who knows `Where("x = ?", v)`. Every query ends in a terminal call that takes `ctx`.
- **A newer ecosystem.** Fewer drivers, plugins and Stack Overflow answers than GORM has, and it needs Go 1.27.

## Run

```sh
cd before && go test ./...
cd ../after && go test ./...
```

To serve one of them on :8080 (the database is created as `app.db` in the folder):

```sh
go run .
curl localhost:8080/users/1/posts?limit=5
curl -X PUT localhost:8080/users/1 -d '{"name":"Ada","age":36}'
curl -X PATCH localhost:8080/users/1 -d '{"age":0}'
```

The tables start empty, so all three answer 404 until you insert a user. (With GORM, the `PUT` inserts it.)
