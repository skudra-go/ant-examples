package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/logging"
)

// apiError is an error a handler chose the answer to: a status and the spec's
// {"errors": {"field": ["message", ...]}} body.
type apiError struct {
	status int
	errors map[string][]string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("%d %v", e.status, e.errors)
}

func newError(status int, field, message string) *apiError {
	return &apiError{status: status, errors: map[string][]string{field: {message}}}
}

// unauthorized is a 401: a missing or bad token, or wrong credentials.
func unauthorized(field, message string) error {
	return newError(http.StatusUnauthorized, field, message)
}

// forbidden is a 403: the caller is known, but the resource is not theirs.
func forbidden(resource string) error {
	return newError(http.StatusForbidden, resource, "forbidden")
}

// notFound is a 404. The key names the resource, as the spec asks.
func notFound(resource string) error {
	return newError(http.StatusNotFound, resource, "not found")
}

// conflict is a 409 for fields that are already taken.
func conflict(taken fieldErrors) error {
	return &apiError{status: http.StatusConflict, errors: taken}
}

// invalid is a 422 for fields that failed validation.
func invalid(problems fieldErrors) error {
	return &apiError{status: http.StatusUnprocessableEntity, errors: problems}
}

// orNotFound turns ant.ErrNotFound into the 404 for resource, and leaves every
// other error as it is.
func orNotFound(err error, resource string) error {
	if errors.Is(err, ant.ErrNotFound) {
		return notFound(resource)
	}

	return err
}

// fail is the one place that turns an error into a response. A handler returns
// an *apiError when it knows the answer. Anything else is an ant error, and
// ant.KindOf says what the client can do about it: the same decision on every
// database, from the SQLSTATE or the sentinel.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var chosen *apiError

	if errors.As(err, &chosen) {
		writeJSON(w, r, chosen.status, errorBody(chosen.errors))

		return
	}

	switch ant.KindOf(err) {
	case ant.KindNotFound:
		writeJSON(
			w,
			r,
			http.StatusNotFound,
			errorBody(map[string][]string{"resource": {"not found"}}),
		)
	case ant.KindInvalid:
		writeJSON(
			w,
			r,
			http.StatusUnprocessableEntity,
			errorBody(map[string][]string{"body": {"is invalid"}}),
		)
	case ant.KindConflict:
		writeJSON(w, r, http.StatusConflict, errorBody(conflictFields(err)))
	case ant.KindRetry, ant.KindUnavailable:
		// Nothing was committed. The client may try again.
		w.Header().Set("Retry-After", "1")
		logging.From(r.Context()).Warn("database unavailable", "error", safeText(err))

		writeJSON(
			w,
			r,
			http.StatusServiceUnavailable,
			errorBody(map[string][]string{"database": {"is unavailable"}}),
		)
	case ant.KindCanceled:
		// The client stopped waiting. Nobody reads the answer.
		w.WriteHeader(statusClientClosed)
	default:
		logging.From(r.Context()).Error("request failed", "error", safeText(err))

		writeJSON(
			w,
			r,
			http.StatusInternalServerError,
			errorBody(map[string][]string{"server": {"internal error"}}),
		)
	}
}

// statusClientClosed is the status nginx uses for a client that went away.
const statusClientClosed = 499

// conflictFields names what conflicted when a handler did not say: a row
// someone else changed first, or a unique constraint it did not check.
func conflictFields(err error) map[string][]string {
	if ant.IsUniqueViolation(err) {
		return map[string][]string{"resource": {"has already been taken"}}
	}

	return map[string][]string{"resource": {"was changed by someone else"}}
}

// safeText is what a log may say about err. For a database error that is ant's
// classification, which cannot quote a value that was bound to the statement.
func safeText(err error) string {
	if ant.FailedSQL(err) != "" {
		return ant.SafeErrorText(err)
	}

	return err.Error()
}

func errorBody(errs map[string][]string) map[string]any {
	return map[string]any{"errors": errs}
}
