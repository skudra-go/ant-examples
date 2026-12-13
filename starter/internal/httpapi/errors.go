package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/skudra-go/ant"
)

// errBadRequest marks a request the handler could not read: a body that is not
// JSON, or a path or query parameter of the wrong shape.
var errBadRequest = errors.New("bad request")

// writeError answers a failed request, in one place for every handler:
//
//   - 422 with each failed field rule, by its JSON name
//   - 400 for a request the handler could not read, or a value the query could
//     not use, such as a page number below 1
//   - 404, 409 and 503 from ant.KindOf
//   - 500 for anything else, logged without values
//
// ant.KindOf sorts any error ant returns, the driver's included, and an error
// of the app's own that wraps an ant sentinel, as fmt.Errorf("user %d: %w", id,
// ant.ErrNotFound) does.
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	if fields := fieldErrors(err); len(fields) > 0 {
		writeJSON(
			w,
			http.StatusUnprocessableEntity,
			map[string]any{
				"error":  "invalid",
				"fields": fields,
			},
		)

		return
	}

	if tooLarge, ok := errors.AsType[*http.MaxBytesError](err); ok {
		writeJSON(
			w,
			http.StatusRequestEntityTooLarge,
			map[string]any{
				"error": "body is larger than " + strconv.FormatInt(tooLarge.Limit, 10) + " bytes",
			},
		)

		return
	}

	if errors.Is(err, errBadRequest) {
		writeMessage(w, http.StatusBadRequest, err.Error())

		return
	}

	switch kind := ant.KindOf(err); kind {
	case ant.KindNotFound:
		writeMessage(w, http.StatusNotFound, "not found")
	case ant.KindInvalid:
		writeMessage(w, http.StatusBadRequest, "invalid request")
	case ant.KindConflict:
		writeMessage(w, http.StatusConflict, "conflict")
	case ant.KindRetry, ant.KindUnavailable:
		w.Header().Set("Retry-After", "1")
		writeMessage(w, http.StatusServiceUnavailable, "try again")
	case ant.KindCanceled:
		// The client stopped waiting, so nobody reads the answer. 499 is
		// nginx's code for it, and keeps these out of the 5xx count.
		w.WriteHeader(499)
	default:
		// ant.SafeErrorText leaves out values, such as an email in a unique
		// violation's message. Never send err.Error() to a client.
		slog.ErrorContext(
			r.Context(),
			"request failed",
			"method",
			r.Method,
			"path",
			r.URL.Path,
			"kind",
			kind,
			"error",
			ant.SafeErrorText(err),
			"sql",
			ant.FailedSQL(err),
		)

		writeMessage(w, http.StatusInternalServerError, "internal error")
	}
}

// fieldErrors returns the message of each failed field rule in err, by the
// field's JSON name. A write joins one *ant.ValidationError per failing field,
// so this walks the joined tree rather than stopping at the first.
func fieldErrors(err error) map[string]string {
	fields := map[string]string{}

	var walk func(error)

	walk = func(err error) {
		switch e := err.(type) {
		case *ant.ValidationError:
			fields[e.Field] = e.Err.Error()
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

func writeMessage(w http.ResponseWriter, status int, message string) {
	writeJSON(
		w,
		status,
		map[string]string{"error": message},
	)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn(
			"write response",
			"error",
			err,
		)
	}
}
