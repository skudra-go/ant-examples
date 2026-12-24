// Command server serves the RealWorld "Conduit" API on net/http, with ant for
// the database.
//
// It reads four environment variables, all optional:
//
//	ADDR                listen address, default :8080
//	DATABASE_URL        PostgreSQL DSN, default the database from docker-compose.yml
//	CONDUIT_JWT_SECRET  key that signs tokens, default an insecure development key
//	LOG_LEVEL           debug, info, warn or error, default info; debug logs every SQL statement
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/database"
	"github.com/skudra-go/ant-examples/examples/conduit/internal/httpapi"
)

const devSecret = "conduit-development-secret-change-me"

func main() {
	err := run()
	if err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := newLogger(os.Getenv("LOG_LEVEL"))

	db, err := database.Open(ctx, env("DATABASE_URL", database.DefaultDSN))
	if err != nil {
		return err
	}

	defer db.Close()

	// The server applies pending migrations on start.
	err = database.Migrate(ctx, db)
	if err != nil {
		return err
	}

	secret := env("CONDUIT_JWT_SECRET", devSecret)
	if secret == devSecret {
		logger.Warn(
			"CONDUIT_JWT_SECRET is not set: tokens are signed with a public development key",
		)
	}

	server := &http.Server{
		Addr: env("ADDR", ":8080"),
		Handler: httpapi.New(httpapi.Config{
			DB:     db,
			Secret: []byte(secret),
			Logger: logger,
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	failed := make(chan error, 1)

	go func() { failed <- server.ListenAndServe() }()

	logger.Info("listening", "addr", server.Addr)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	// ListenAndServe returns as soon as Shutdown is called, and Shutdown once the
	// requests in flight are done. Returning before that would close the
	// database under them.
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	return server.Shutdown(shutdown)
}

func newLogger(level string) *slog.Logger {
	var l slog.Level

	// An empty or unknown level stays at info.
	_ = l.UnmarshalText([]byte(level))

	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: l}))
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}

	return fallback
}
