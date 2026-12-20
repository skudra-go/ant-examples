package router

import (
	"errors"
	"net/http"

	"azugo.io/azugo"
	"github.com/google/uuid"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant-examples/playground/services"
)

// fail answers a request whose work failed:
//
//   - 422 with every failed field rule, by the field's JSON name
//   - 404 for services.ErrNotFound
//   - 409 for services.ErrConflict
//   - 400 for a cursor the client changed
//
// Anything else is the framework's 500.
func fail(ctx *azugo.Context, err error) {
	if fields := services.FieldErrors(err); len(fields) > 0 {
		messages := map[string]string{}

		for _, f := range fields {
			if _, seen := messages[f.Field]; !seen {
				messages[f.Field] = f.Err.Error()
			}
		}

		reply(ctx, http.StatusUnprocessableEntity, map[string]any{"errors": messages})

		return
	}

	switch {
	case errors.Is(err, services.ErrNotFound):
		reply(ctx, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, services.ErrConflict):
		reply(ctx, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, ant.ErrCursor):
		reply(ctx, http.StatusBadRequest, map[string]string{"error": "invalid cursor"})
	default:
		ctx.Error(err)
	}
}

func reply(ctx *azugo.Context, status int, body any) {
	ctx.StatusCode(status)
	ctx.JSON(body)
}

// badRequest answers a body or parameter that can't be read.
func badRequest(ctx *azugo.Context, message string) {
	reply(ctx, http.StatusBadRequest, map[string]string{"error": message})
}

// pathID reads a UUID path parameter, answering 400 if it isn't one.
func pathID(ctx *azugo.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(ctx.Params.String(name))
	if err != nil {
		badRequest(ctx, name+" is not a UUID")

		return uuid.Nil, false
	}

	return id, true
}
