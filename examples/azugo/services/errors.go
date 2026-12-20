// Package services holds the business logic. It knows about models and ant, and
// nothing about HTTP, so a command or a test can call it directly.
package services

import (
	"errors"
	"fmt"

	"github.com/skudra-go/ant"
)

// Errors a caller can act on. The router turns them into status codes.
var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
)

// notFound turns ant's ErrNotFound into this package's, so callers match one
// error whatever the layer below says.
func notFound(err error, what string) error {
	if errors.Is(err, ant.ErrNotFound) {
		return fmt.Errorf("%s: %w", what, ErrNotFound)
	}

	return err
}

// FieldError is one failed field rule.
type FieldError struct {
	Model string // the model's type name, as "User"
	Field string // the field's JSON name, as the client sent it: "email"
	Err   error  // the rule's error, as validate.ErrRequired
}

// FieldErrors returns every failed field rule in err, in the order ant checked
// them. ant joins one *ant.ValidationError per failing field with errors.Join,
// even when only one fails, so a type assertion never matches: this walks the
// joins, and any fmt.Errorf("...: %w") wrapped around them.
//
// An error from a model's Validate method is not an *ant.ValidationError, and
// is not in the result.
func FieldErrors(err error) []FieldError {
	var fields []FieldError

	var walk func(error)

	walk = func(err error) {
		switch e := err.(type) {
		case *ant.ValidationError:
			fields = append(
				fields,
				FieldError{
					Model: e.Model,
					Field: e.Field,
					Err:   e.Err,
				},
			)
		case interface{ Unwrap() []error }:
			for _, inner := range e.Unwrap() {
				walk(inner)
			}
		case interface{ Unwrap() error }:
			walk(e.Unwrap())
		}
	}

	walk(err)

	return fields
}
