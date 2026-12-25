package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
)

// The spans that wait when the program stops reach the collector.
func TestStopSendsTheLastSpans(t *testing.T) {
	paths := make(chan string, 1)

	collector := httptest.NewServer(
		http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { paths <- r.URL.Path }),
	)
	defer collector.Close()

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)

	before := otel.GetTracerProvider()
	defer otel.SetTracerProvider(before)

	stop, err := startTracing(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	_, span := otel.Tracer("test").Start(t.Context(), "last")
	span.End()

	if err := stop(t.Context()); err != nil {
		t.Fatal(err)
	}

	select {
	case path := <-paths:
		if path != "/v1/traces" {
			t.Errorf("the spans went to %s", path)
		}
	default:
		t.Error("no spans arrived")
	}
}
