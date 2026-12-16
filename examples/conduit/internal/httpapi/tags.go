package httpapi

import (
	"net/http"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/models"
)

func (s *Server) listTags(w http.ResponseWriter, r *http.Request) error {
	// Pluck reads one column into a slice of its type, without building models.
	names, err := ant.Pluck(
		r.Context(),
		dbOf(r).Tags.OrderBy(&models.Tags.Name),
		&models.Tags.Name,
	)
	if err != nil {
		return err
	}

	if names == nil {
		names = []string{}
	}

	writeJSON(w, r, http.StatusOK, map[string]any{"tags": names})

	return nil
}
