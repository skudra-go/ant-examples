package antlaravel

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/db"
)

// transaction runs ant's statements in a Laravel transaction. ant opens a
// savepoint for its Tx and its writes, and each becomes a nested Laravel
// transaction, which is a savepoint too. Sent as plain statements they would be
// lost under test, where Laravel puts every statement of a transaction in a
// savepoint of its own and releases the one before, with all that came after it.
//
// While one is open, a query on the outer transaction fails with Laravel's
// db.ErrSavepointOpen, as it does inside any nested db.Transaction.
type transaction struct {
	outer      *db.DB
	savepoints []savepoint // the open ones, innermost last
}

type savepoint struct {
	name string
	tx   *db.DB
}

// current returns the innermost open transaction.
func (t *transaction) current() *db.DB {
	if n := len(t.savepoints); n > 0 {
		return t.savepoints[n-1].tx
	}

	return t.outer
}

func (t *transaction) QueryContext(
	ctx context.Context,
	query string,
	args ...any,
) (*sql.Rows, error) {
	return t.current().QueryContext(ctx, query, args...)
}

func (t *transaction) ExecContext(
	ctx context.Context,
	query string,
	args ...any,
) (sql.Result, error) {
	// These are the commands ant sends on PostgreSQL, word for word.
	if name, ok := strings.CutPrefix(query, "ROLLBACK TO SAVEPOINT "); ok {
		return t.end(name, func(tx *db.DB) error { return tx.Rollback(ctx) })
	}

	if name, ok := strings.CutPrefix(query, "RELEASE SAVEPOINT "); ok {
		return t.end(name, func(tx *db.DB) error {
			err := tx.Commit(ctx)
			if err == nil {
				return nil
			}

			// A savepoint that can't be released is rolled back, as
			// db.Transaction does, so that the outer transaction can go on.
			// Rollback does nothing to one that ended.
			return errors.Join(err, tx.Rollback(ctx))
		})
	}

	if name, ok := strings.CutPrefix(query, "SAVEPOINT "); ok {
		tx, err := t.current().Begin(ctx)
		if err != nil {
			return nil, err
		}

		t.savepoints = append(t.savepoints, savepoint{name, tx})

		return driver.RowsAffected(0), nil
	}

	return t.current().ExecContext(ctx, query, args...)
}

// end ends the innermost savepoint, which ant ends first.
func (t *transaction) end(name string, with func(*db.DB) error) (sql.Result, error) {
	n := len(t.savepoints)
	if n == 0 || t.savepoints[n-1].name != name {
		return nil, fmt.Errorf("antlaravel: savepoint %s is not the innermost one open", name)
	}

	tx := t.savepoints[n-1].tx
	t.savepoints = t.savepoints[:n-1]

	if err := with(tx); err != nil {
		return nil, err
	}

	return driver.RowsAffected(0), nil
}
