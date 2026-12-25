package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/anttest"
	antotel "github.com/skudra-go/ant/contrib/otel"

	"github.com/skudra-go/ant-examples/examples/tracing/shop"
)

var (
	shared   *shop.DB // nil when PostgreSQL is not running
	recorder = tracetest.NewSpanRecorder()
)

func TestMain(m *testing.M) {
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := shop.Open(ctx, dsn(), ant.WithInterceptor(antotel.New(otel.Tracer("ant"))))

	switch {
	case ant.KindOf(err) == ant.KindUnavailable:
		log.Printf("the tests skip, start PostgreSQL with docker compose up -d --wait: %v", err)
	case err != nil:
		log.Fatal(err)
	default:
		shared = db

		if err := shop.Seed(ctx, db); err != nil {
			log.Fatal(err)
		}
	}

	os.Exit(m.Run())
}

// send sends a request to an API on db, and returns the answer and the spans of the
// request's trace. The request's own span is the last, because it ends last.
func send(
	t *testing.T,
	db *shop.DB,
	method, path, body string,
) (*httptest.ResponseRecorder, []sdktrace.ReadOnlySpan) {
	t.Helper()

	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	newAPI(db).ServeHTTP(w, r)

	var spans []sdktrace.ReadOnlySpan

	for _, span := range recorder.Ended() {
		if span.SpanContext().TraceID().String() == w.Header().Get("Trace-Id") {
			spans = append(spans, span)
		}
	}

	if len(spans) == 0 {
		t.Fatalf("%s %s: no spans with the trace ID %q", method, path, w.Header().Get("Trace-Id"))
	}

	return w, spans
}

func isolate(t *testing.T, options ...anttest.Option) *shop.DB {
	t.Helper()

	if shared == nil {
		t.Skip("PostgreSQL is not running")
	}

	return anttest.Isolate(t, shared, options...)
}

// Include reads ten orders in four statements. The loop takes one, and two more for
// each order.
func TestAListTakesFourStatements(t *testing.T) {
	db := isolate(t, anttest.NoDiagnostics()) // the slow list would fail the test

	for path, want := range map[string]int{"/orders": 4, "/orders/slow": 21} {
		w, spans := send(t, db, http.MethodGet, path, "")
		if w.Code != http.StatusOK {
			t.Fatalf("%s answered %d: %s", path, w.Code, w.Body)
		}

		request := spans[len(spans)-1]
		if request.Name() != "GET "+path {
			t.Errorf("the span of %s is named %q", path, request.Name())
		}

		statements := spans[:len(spans)-1]
		if len(statements) != want {
			t.Errorf("%s ran %d statements, want %d", path, len(statements), want)
		}

		for _, span := range statements {
			if span.Parent().SpanID() != request.SpanContext().SpanID() {
				t.Errorf("%s: %s is not a child of the request", path, span.Name())
			}
		}
	}
}

func TestARequestIsNamedAfterItsRoute(t *testing.T) {
	db := isolate(t)

	w, spans := send(t, db, http.MethodGet, "/orders/-1", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("got %d: %s", w.Code, w.Body)
	}

	if name := spans[len(spans)-1].Name(); name != "GET /orders/{id}" {
		t.Errorf("the span is named %q", name)
	}
}

func TestACheckoutHoldsItsTransaction(t *testing.T) {
	db := isolate(t)
	customer, cup, _ := stock(t, db)

	body := fmt.Sprintf(
		`{"customerId":%d,"items":[{"productId":%d,"quantity":2}]}`,
		customer.ID,
		cup.ID,
	)

	w, spans := send(t, db, http.MethodPost, "/orders", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("got %d: %s", w.Code, w.Body)
	}

	var order shop.Order
	if err := json.Unmarshal(w.Body.Bytes(), &order); err != nil {
		t.Fatal(err)
	}

	if order.Total != 2*cup.Price || len(order.Lines) != 1 {
		t.Errorf("got a total of %d and %d lines", order.Total, len(order.Lines))
	}

	if left := stockOf(t, db, cup); left != 3 {
		t.Errorf("%d cups are left, want 3", left)
	}

	checkout, request := spans[len(spans)-2], spans[len(spans)-1]
	if checkout.Name() != "checkout" ||
		checkout.Parent().SpanID() != request.SpanContext().SpanID() {
		t.Fatalf("%q is not the checkout, inside the request", checkout.Name())
	}

	for _, span := range spans[:len(spans)-2] {
		if span.Parent().SpanID() != checkout.SpanContext().SpanID() {
			t.Errorf("%s is not inside the checkout", span.Name())
		}
	}

	if got := attributeOf(checkout, "order.id"); got.AsInt64() != order.ID {
		t.Errorf("the span has order.id %d, want %d", got.AsInt64(), order.ID)
	}
}

func TestACheckoutThatFailsTakesNothing(t *testing.T) {
	db := isolate(t)
	customer, cup, samovar := stock(t, db)

	tests := map[string]struct {
		items  string
		status int
		reason string
	}{
		"out of stock": {
			fmt.Sprintf(
				`{"productId":%d,"quantity":2},{"productId":%d,"quantity":1}`,
				cup.ID,
				samovar.ID,
			),
			http.StatusConflict,
			fmt.Sprintf("out of stock: product %d", samovar.ID),
		},
		"none of a product": {
			fmt.Sprintf(`{"productId":%d,"quantity":0}`, cup.ID),
			http.StatusBadRequest,
			shop.ErrBadCart.Error(),
		},
		"an empty cart": {"", http.StatusBadRequest, shop.ErrBadCart.Error()},
		"an unknown product": {
			`{"productId":-1,"quantity":1}`,
			http.StatusNotFound,
			"database error (not found)",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			body := fmt.Sprintf(`{"customerId":%d,"items":[%s]}`, customer.ID, tt.items)

			w, spans := send(t, db, http.MethodPost, "/orders", body)
			if w.Code != tt.status {
				t.Errorf("got %d, want %d: %s", w.Code, tt.status, w.Body)
			}

			checkout := spans[len(spans)-2]
			if got := checkout.Status(); got.Code != codes.Error || got.Description != tt.reason {
				t.Errorf("the checkout's span ended with %v %q", got.Code, got.Description)
			}

			if left := stockOf(t, db, cup); left != 5 {
				t.Errorf("%d cups are left, want 5", left)
			}
		})
	}
}

// PostgreSQL's own message quotes the email. The span and the answer leave it out.
func TestATakenEmailStaysOutOfTheTrace(t *testing.T) {
	db := isolate(t)
	customer, _, _ := stock(t, db)

	body := fmt.Sprintf(`{"name":"Bo","email":%q}`, customer.Email)

	w, spans := send(t, db, http.MethodPost, "/customers", body)
	if w.Code != http.StatusConflict {
		t.Fatalf("got %d: %s", w.Code, w.Body)
	}

	if strings.Contains(w.Body.String(), customer.Email) {
		t.Errorf("the answer quotes the email: %s", w.Body)
	}

	var failed int

	for _, span := range spans {
		if span.Status().Code == codes.Error {
			failed++
		}

		if strings.Contains(
			fmt.Sprint(span.Status(), span.Attributes(), span.Events()),
			customer.Email,
		) {
			t.Errorf("the span %s holds the email", span.Name())
		}
	}

	if failed != 1 {
		t.Errorf("%d spans failed, want the insert's alone", failed)
	}
}

// stock inserts a customer, a cup of which there are five, and a samovar of which
// there are none.
func stock(t *testing.T, db *shop.DB) (*shop.Customer, *shop.Product, *shop.Product) {
	t.Helper()

	customer := &shop.Customer{Name: "Ida", Email: "ida@test.example"}
	if err := db.Customers.Insert(t.Context(), customer); err != nil {
		t.Fatal(err)
	}

	cup := &shop.Product{Name: "Cup", Price: 700, Stock: 5}
	samovar := &shop.Product{Name: "Samovar", Price: 19_900}

	if err := db.Products.Insert(t.Context(), cup, samovar); err != nil {
		t.Fatal(err)
	}

	return customer, cup, samovar
}

func stockOf(t *testing.T, db *shop.DB, product *shop.Product) int {
	t.Helper()

	found, err := db.Products.Find(t.Context(), product.ID)
	if err != nil {
		t.Fatal(err)
	}

	return found.Stock
}

func attributeOf(span sdktrace.ReadOnlySpan, key attribute.Key) attribute.Value {
	for _, a := range span.Attributes() {
		if a.Key == key {
			return a.Value
		}
	}

	return attribute.Value{}
}
