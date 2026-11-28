package router

import (
	"errors"
	"net/http"
	"reflect"
	"strings"

	"azugo.io/azugo"
	"github.com/google/uuid"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant-examples/playground/models"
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
			name := jsonName(f.Model, f.Field)
			if _, seen := messages[name]; !seen {
				messages[name] = f.Err.Error()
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

// modelTypes holds the models a field rule can name, by the type name ValidationError gives.
var modelTypes = map[string]reflect.Type{
	"User":       reflect.TypeFor[models.User](),
	"Project":    reflect.TypeFor[models.Project](),
	"Task":       reflect.TypeFor[models.Task](),
	"Membership": reflect.TypeFor[models.Membership](),
}

// jsonName turns the Go field a rule names into the key the client sent, so
// {"errors":{"email":...}} matches the body's "email" rather than Go's "Email".
func jsonName(model, field string) string {
	t, ok := modelTypes[model]
	if !ok {
		return field
	}

	f, ok := t.FieldByName(field)
	if !ok {
		return field
	}

	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	if name == "" || name == "-" {
		return field
	}

	return name
}
