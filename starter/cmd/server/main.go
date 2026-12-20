// Command server serves the JSON API. It reads its settings from the
// environment:
//
//	DATABASE_URL  the PostgreSQL connection string (required)
//	ADDR          the address to listen on, :8080 by default
//
// Apply the migrations first, with make migrate or go run ./cmd/migrate up.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"

	"github.com/skudra-go/ant-examples/starter/internal/httpapi"
	"github.com/skudra-go/ant-examples/starter/internal/models"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if err := run(); err != nil {
		slog.Error(
			"server stopped",
			"error",
			err,
		)

		os.Exit(1)
	}
}

func run() error {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is not set")
	}

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}

	// ctx ends on Ctrl+C, or on the SIGTERM that docker stop and Kubernetes
	// send.
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	// One ant.Open for the whole process. The context it returns does not
	// track changes, so every request can share it; each request gets a
	// session of its own in httpapi.WithSession. Close it last, after the
	// server has finished its requests.
	db, err := ant.Open[models.AppDB](ctx, postgres.Dialect, dsn)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}

	defer db.Close()

	server := &http.Server{
		Addr:              addr,
		Handler:           httpapi.New(db),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	failed := make(chan error, 1)

	go func() {
		slog.Info(
			"listening",
			"addr",
			addr,
		)

		failed <- server.ListenAndServe()
	}()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	slog.Info("shutting down")

	// Stop taking requests and wait for the ones in flight, for up to ten
	// seconds. Past that, run returns and the process exits, and the database
	// rolls back any transaction left open when its connection drops.
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	return server.Shutdown(shutdown)
}
