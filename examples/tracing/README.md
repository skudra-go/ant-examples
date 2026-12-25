# tracing

A small shop with chi and ant, where every request leaves a trace in Jaeger: the route, the transaction, and each SQL statement with its time. Needs Go 1.27 or later, and Docker.

```sh
docker compose up -d --wait    # PostgreSQL on port 15445, Jaeger on 16686
go run .
```

In another terminal, send one request of each kind and get a link to each trace:

```sh
go run . tour
```

```text
one order, with what belongs to it    GET  /orders/1     200  http://localhost:16686/trace/782fec9a…
ten orders, the same way              GET  /orders       200  http://localhost:16686/trace/66a72788…
the same ten, with queries in a loop  GET  /orders/slow  200  http://localhost:16686/trace/58e8f07a…
a checkout, in a transaction          POST /orders       201  http://localhost:16686/trace/f359c556…
a checkout that is rolled back        POST /orders       409  http://localhost:16686/trace/663d7c55…
an email that is taken                POST /customers    409  http://localhost:16686/trace/6d0bd9a1…
```

## What to look for

| Trace | What it shows |
| --- | --- |
| `GET /orders` and `GET /orders/slow` | The same ten orders. `Include` reads them in 4 statements, the loop in 21, one after the other. This is what an N+1 looks like |
| `POST /orders`, 201 | A `checkout` span of the shop's own, with the whole transaction in it from `db.begin` to `db.commit`. The rows it locks with `ForUpdate` stay locked for that long |
| `POST /orders`, 409 | The second product is out of stock, so the trace ends in `db.rollback`, and the span says why |
| `POST /customers`, 409 | The insert is marked as failed. Open it, then *show all* under *Events*: `SQLSTATE 23505 (conflict)`. PostgreSQL's own message quotes the email, so it is left out |

Each statement's span has its SQL with placeholders, never the values.

## Where it is set up

| | |
| --- | --- |
| [tracing.go](tracing.go) | Sends the spans to Jaeger over OTLP. Any OpenTelemetry collector works: set `OTEL_EXPORTER_OTLP_ENDPOINT` |
| [main.go](main.go) | Opens the database with `ant.WithInterceptor(antotel.New(...))`. That one line gives every statement a span |
| [api.go](api.go) | `otelhttp` starts a span for each request, and its `RouteMiddleware` names it after chi's route. Every handler passes `r.Context()` on, which is what puts the statements inside the request |
| [shop/checkout.go](shop/checkout.go) | The one span written by hand, around the transaction |

Another router needs its own middleware for the first span, such as `otelgin` for Gin. The rest stays as it is. The [routers](../routers/) example shows which context each one gives ant.

Every answer has a `Trace-Id` header. When someone reports a slow request, that ID finds its trace.

`go test ./...` checks the traces themselves, against the PostgreSQL from `docker compose`: that a list takes four statements, that the transaction is inside the checkout, and that a taken email is in no span.
