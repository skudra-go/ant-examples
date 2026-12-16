// Package logging carries a request's logger in its context. The HTTP
// middleware puts one there with the request ID, and ant's statement
// interceptor (internal/database) logs through it, so a slow or failed SQL
// statement shows up with the request that ran it.
package logging

import (
	"context"
	"log/slog"
)

type key struct{}

// With returns a context that carries logger.
func With(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, key{}, logger)
}

// From returns the logger With stored, or the default logger.
func From(ctx context.Context) *slog.Logger {
	if logger, ok := ctx.Value(key{}).(*slog.Logger); ok {
		return logger
	}

	return slog.Default()
}
