package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/trace"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/tracing/shop"
)

var errBadRequest = errors.New("bad request")

type api struct{ db *shop.DB }

// newAPI returns the routes, inside a handler that starts a span for each request.
func newAPI(db *shop.DB) http.Handler {
	a := api{db}

	r := chi.NewRouter()

	// chi knows the route once it has found the handler, so its name reaches the
	// span from in here: GET /orders/{id}, one name for every order.
	r.Use(otelhttp.RouteMiddleware, sendTraceID)

	r.Get("/orders", a.list)
	r.Get("/orders/slow", a.listSlowly)
	r.Get("/orders/{id}", a.get)
	r.Post("/orders", a.checkout)
	r.Post("/customers", a.signUp)

	return otelhttp.NewHandler(r, "", otelhttp.WithRouteTracking())
}

// sendTraceID gives the client the trace ID, to quote when it reports a problem.
func sendTraceID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := trace.SpanContextFromContext(r.Context()).TraceID()
		w.Header().Set("Trace-Id", id.String())

		next.ServeHTTP(w, r)
	})
}

func (a api) list(w http.ResponseWriter, r *http.Request) {
	orders, err := shop.Recent(r.Context(), a.db, 10)
	answer(w, http.StatusOK, orders, err)
}

func (a api) listSlowly(w http.ResponseWriter, r *http.Request) {
	orders, err := shop.RecentSlowly(r.Context(), a.db, 10)
	answer(w, http.StatusOK, orders, err)
}

func (a api) get(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		answer(w, 0, nil, errBadRequest)

		return
	}

	order, err := shop.Get(r.Context(), a.db, id)
	answer(w, http.StatusOK, order, err)
}

func (a api) checkout(w http.ResponseWriter, r *http.Request) {
	var cart shop.Cart
	if json.NewDecoder(r.Body).Decode(&cart) != nil {
		answer(w, 0, nil, errBadRequest)

		return
	}

	order, err := shop.Checkout(r.Context(), a.db, cart)
	answer(w, http.StatusCreated, order, err)
}

func (a api) signUp(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Email string }
	if json.NewDecoder(r.Body).Decode(&in) != nil || in.Name == "" || in.Email == "" {
		answer(w, 0, nil, errBadRequest)

		return
	}

	customer := &shop.Customer{Name: in.Name, Email: in.Email}
	err := a.db.Customers.Insert(r.Context(), customer)
	answer(w, http.StatusCreated, customer, err)
}

// answer writes body, or the status and message that err calls for.
func answer(w http.ResponseWriter, status int, body any, err error) {
	if err != nil {
		var message string

		status, message = statusOf(err)
		body = map[string]string{"error": message}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(body) // the client is gone if this fails
}

// statusOf returns the status and the message that answer err. The message is never
// err's own, which can hold a value from the database.
func statusOf(err error) (int, string) {
	switch {
	case errors.Is(err, errBadRequest), errors.Is(err, shop.ErrBadCart):
		return http.StatusBadRequest, "bad request"
	case errors.Is(err, shop.ErrOutOfStock):
		return http.StatusConflict, "out of stock"
	}

	switch ant.KindOf(err) {
	case ant.KindNotFound:
		return http.StatusNotFound, "not found"
	case ant.KindInvalid:
		return http.StatusUnprocessableEntity, "invalid"
	case ant.KindConflict:
		return http.StatusConflict, "conflict"
	case ant.KindRetry, ant.KindUnavailable:
		return http.StatusServiceUnavailable, "try again"
	case ant.KindCanceled:
		return 499, "" // the client stopped waiting
	}

	return http.StatusInternalServerError, "internal error"
}
