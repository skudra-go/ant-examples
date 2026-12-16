package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/logging"
)

// maxBody is the largest request body the API reads.
const maxBody = 1 << 20

// decode reads a request body of the form {"<key>": {...}} into an input
// struct. Handlers decode into input structs, never into models: a body that
// decoded into a model could set its ID, its timestamps or its version.
func decode[T any](w http.ResponseWriter, r *http.Request, key string) (T, error) {
	var zero, in T

	var envelope map[string]json.RawMessage

	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&envelope)
	if err != nil {
		return zero, invalid(fieldErrors{"body": {"is not valid JSON"}})
	}

	raw, ok := envelope[key]
	if !ok || string(raw) == "null" {
		return zero, invalid(fieldErrors{key: {"can't be blank"}})
	}

	err = json.Unmarshal(raw, &in)
	if err != nil {
		return zero, invalid(fieldErrors{key: {"is invalid"}})
	}

	return in, nil
}

// optional is a JSON field that can be absent, null or a value. A plain
// pointer cannot tell absent from null, and the spec treats them differently:
// "bio": null clears the bio, while "email": null is an error.
type optional[T any] struct {
	Set   bool
	Null  bool
	Value T
}

// UnmarshalJSON implements json.Unmarshaler. encoding/json calls it for a
// null too, but never for an absent key, so Set tells the two apart.
func (o *optional[T]) UnmarshalJSON(data []byte) error {
	o.Set = true

	if string(data) == "null" {
		o.Null = true

		return nil
	}

	return json.Unmarshal(data, &o.Value)
}

// writeJSON marshals first, so a value that cannot be encoded becomes a 500
// and not half a body.
func writeJSON(w http.ResponseWriter, r *http.Request, status int, body any) {
	data, err := json.Marshal(body)
	if err != nil {
		logging.From(r.Context()).Error("encode response", "error", err.Error())

		status = http.StatusInternalServerError
		data = []byte(`{"errors":{"server":["internal error"]}}`)
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	_, _ = w.Write(data)
}
