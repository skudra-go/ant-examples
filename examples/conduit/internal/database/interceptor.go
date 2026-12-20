package database

import (
	"context"
	"log/slog"
	"time"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/logging"
)

// slowStatement is the duration from which a statement is logged as slow.
const slowStatement = 200 * time.Millisecond

// statementLog is an ant.Interceptor: ant calls Before and After around every
// statement. It logs through the request's logger, so each line carries the
// request ID. Debug lines show the SQL with its placeholders, and never the
// values, which can hold a password hash.
type statementLog struct{}

// Before implements ant.Interceptor. Returning an error here would stop the
// statement.
func (statementLog) Before(ctx context.Context, _ *ant.Statement) (context.Context, error) {
	return ctx, nil
}

// After implements ant.Interceptor.
func (statementLog) After(ctx context.Context, s *ant.Statement, o ant.Outcome) {
	logger := logging.From(ctx)

	attrs := []slog.Attr{
		slog.String("sql", s.SQL),
		slog.Duration("duration", o.Duration),
	}

	switch {
	case o.Err != nil:
		// A constraint failure the API answers with a 409 is expected. Only
		// the kinds that point at a bug or an outage are errors.
		level := slog.LevelWarn

		if ant.KindOf(o.Err) == ant.KindInternal || ant.KindOf(o.Err) == ant.KindUnavailable {
			level = slog.LevelError
		}

		// SafeErrorText leaves out the driver's text, which can quote a value.
		attrs = append(attrs, slog.String("error", ant.SafeErrorText(o.Err)))
		logger.LogAttrs(ctx, level, "statement failed", attrs...)
	case o.Duration >= slowStatement:
		logger.LogAttrs(ctx, slog.LevelWarn, "slow statement", attrs...)
	default:
		logger.LogAttrs(ctx, slog.LevelDebug, "statement", attrs...)
	}
}
