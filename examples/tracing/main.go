// Command tracing serves a small shop with chi and ant, and sends a trace of every
// request to Jaeger:
//
//	docker compose up -d --wait
//	go run .         # the server
//	go run . tour    # in another terminal: sends requests, prints a link to each trace
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.opentelemetry.io/otel"

	"github.com/skudra-go/ant"
	antotel "github.com/skudra-go/ant/contrib/otel"

	"github.com/skudra-go/ant-examples/examples/tracing/shop"
)

const (
	address    = "localhost:8080"
	defaultDSN = "postgres://shop:shop@localhost:15445/shop"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	command := serve

	if len(os.Args) > 1 {
		if os.Args[1] != "tour" {
			log.Fatal("usage: go run . [tour]")
		}

		command = tour
	}

	if err := command(ctx); err != nil {
		log.Fatal(err)
	}
}

func serve(ctx context.Context) (err error) {
	stopTracing, err := startTracing(ctx)
	if err != nil {
		return err
	}

	// The last spans are still in memory when the server stops, so this sends them.
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()

		err = errors.Join(err, stopTracing(ctx))
	}()

	db, err := shop.Open(ctx, dsn(), ant.WithInterceptor(antotel.New(otel.Tracer("ant"))))
	if err != nil {
		return err
	}

	defer db.Close()

	if err := shop.Seed(ctx, db); err != nil {
		return err
	}

	server := &http.Server{
		Addr:              address,
		Handler:           newAPI(db),
		ReadHeaderTimeout: 5 * time.Second,
	}

	failed := make(chan error, 1)

	go func() { failed <- server.ListenAndServe() }()

	log.Printf("listening on http://%s, traces on http://localhost:16686", address)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	// The requests that are running get five seconds to finish.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	return server.Shutdown(ctx)
}

func dsn() string {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		return dsn
	}

	return defaultDSN
}
