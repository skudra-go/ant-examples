package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

var errBadPaging = errors.New("limit must be 1 to 100 and offset 0 or more")

// userID reads {id} from the path and writes the 400 itself when it is not a number.
func userID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number")

		return 0, false
	}

	return id, true
}

// paging reads ?limit= and ?offset=, with a default page of 20.
func paging(r *http.Request) (int, int, error) {
	limit, offset := 20, 0
	query := r.URL.Query()

	if v := query.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			return 0, 0, errBadPaging
		}

		limit = n
	}

	if v := query.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return 0, 0, errBadPaging
		}

		offset = n
	}

	return limit, offset, nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
