# hello

ant in one file, on SQLite. Needs Go 1.27 or later.

```sh
go run .
```

```text
Created Alice
Alice is 30 and has 2 posts
Happy birthday, Alice

Next: the quick start at https://skudra.net/quick-start
Start a project from this example:
  go run golang.org/x/tools/cmd/gonew@latest github.com/skudra-go/ant-examples/examples/hello example.com/myapp
  cd myapp
  go run .
```

It creates `hello.db`, saves a user with two posts, loads them back through a session and saves a changed age with `SaveChanges`. Run it again and Alice is a year older. Delete `hello.db` to start over.

The tables are plain SQL so the whole program fits in one file. On a real project, migrations generate that SQL from your structs on all five databases: [blog](../blog/) shows them, and the [migrations docs](https://skudra.net/migrations/overview) explain them.

To start your own project from it, under your own module path:

```sh
go run golang.org/x/tools/cmd/gonew@latest github.com/skudra-go/ant-examples/examples/hello example.com/myapp
cd myapp
go run .
```
