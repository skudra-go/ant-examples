package main

import (
	"context"
	"os"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

// startTracing sends every span to an OpenTelemetry collector, or to anything that
// takes OTLP, as Jaeger does: on localhost:4318, or where
// OTEL_EXPORTER_OTLP_ENDPOINT says. Call stop before the program ends: it
// sends the spans that are still waiting.
func startTracing(ctx context.Context) (stop func(context.Context) error, err error) {
	var options []otlptracehttp.Option

	endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") +
		os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT")

	// The exporter reads both variables. Without them it would use HTTPS.
	if endpoint == "" {
		options = append(options, otlptracehttp.WithInsecure())
	}

	exporter, err := otlptracehttp.New(ctx, options...)
	if err != nil {
		return nil, err
	}

	service, err := resource.Merge(
		resource.Default(),
		resource.NewSchemaless(semconv.ServiceName("shop")),
	)
	if err != nil {
		return nil, err
	}

	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(service),
	)

	otel.SetTracerProvider(provider)

	// A caller that is traced too sends its trace ID in a traceparent header, and
	// this makes the request part of that trace.
	otel.SetTextMapPropagator(propagation.TraceContext{})

	return provider.Shutdown, nil
}
