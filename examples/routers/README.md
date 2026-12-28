# routers

One small API with ant on `net/http`, chi, Gin, Echo and Fiber, on SQLite. Needs Go 1.27 or later.

```sh
go run . gin    # or nethttp, chi, echo, fiber
```

```sh
curl -i localhost:8080/books -H 'Content-Type: application/json' -d '{"title":"Dune","slug":"dune","stock":3}'
curl -i localhost:8080/books/1
curl -i -X PUT localhost:8080/books/1 -H 'Content-Type: application/json' -d '{"title":"Dune","slug":"dune","stock":5}'
curl -i -X PATCH localhost:8080/books/1 -H 'Content-Type: application/json' -d '{"stock":0}'
```

[shop/shop.go](shop/shop.go) holds the model, the database and the function that turns an error into a status. It knows nothing about a router. Each router has one file, which differs in four places:

| Router | Context for ant | Path parameter | Body | Where an error becomes a status |
| --- | --- | --- | --- | --- |
| [net/http](nethttp/api.go) | `r.Context()` | `r.PathValue("id")` | `json.NewDecoder(r.Body)` | a `fail` function |
| [chi](chi/api.go) | `r.Context()` | `chi.URLParam(r, "id")` | `json.NewDecoder(r.Body)` | a `fail` function |
| [Gin](gin/api.go) | `c.Request.Context()` | `c.Param("id")` | `c.ShouldBindJSON` | a middleware that reads `c.Errors` |
| [Echo](echo/api.go) | `c.Request().Context()` | `c.Param("id")` | `c.Bind` | `e.HTTPErrorHandler` |
| [Fiber](fiber/api.go) | `c.Context()` | `c.Params("id")` | `c.Bind().JSON` | `fiber.Config.ErrorHandler` |

## PUT and PATCH

A `PUT` sends the whole book, so its handler writes the whole row and needs no session and no read:

```go
book := in.Book(id) // every field, with the ID from the path
err := db.Books.Update(ctx, book)
```

`Update` writes zeros too, so a field the client left out is cleared. A book that isn't there is `ant.ErrNotFound`, which [shop.Status](shop/shop.go) turns into a 404.

A `PATCH` sends some fields. Its handler starts with `ant.Session(db)`, so the changes it tracks belong to that request alone, loads the book, applies what was sent, and `SaveChanges` writes only the columns that changed.

## When the client leaves

With the first four, a client that hangs up cancels the request's context, and the query with it. Fiber runs on fasthttp, which does not tell the handler, so the query runs on. The Fiber version gives every request a deadline instead.

`go test ./...` checks both: it sends the same requests to every router and compares the answers, then hangs up during a query.
