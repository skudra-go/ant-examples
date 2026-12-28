package httpapi

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/starter/internal/models"
)

// userSorts lists the columns a client may sort users by. A name the map does
// not hold is refused, so a query string never reaches the SQL.
var userSorts = map[string]ant.FieldRef{
	"name":      ant.F(&models.Users.Name),
	"email":     ant.F(&models.Users.Email),
	"createdAt": ant.F(&models.Users.CreatedAt),
}

// listUsers answers GET /users?page=1&size=20&sort=-createdAt with a page of
// users: {"items": [...], "total": 42, "number": 1, "size": 20}. A page or
// size below 1 is ant.ErrPaging, which writeError answers with a 400.
func listUsers(w http.ResponseWriter, r *http.Request) {
	page, err := queryInt(r, "page", 1)
	if err != nil {
		writeError(w, r, err)

		return
	}

	size, err := queryInt(r, "size", 20)
	if err != nil {
		writeError(w, r, err)

		return
	}

	order, err := userOrder(r.URL.Query().Get("sort"))
	if err != nil {
		writeError(w, r, err)

		return
	}

	users, err := Session(r.Context()).Users.
		Query().
		NoTracking().
		Order(
			order,
			ant.F(&models.Users.ID).Asc(), // a tie-breaker, so pages never overlap
		).
		Page(
			r.Context(),
			page,
			min(size, 100),
		)
	if err != nil {
		writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, users)
}

// userOrder reads sort=name or sort=-name, the minus for descending.
func userOrder(sort string) (ant.Sort, error) {
	if sort == "" {
		return ant.F(&models.Users.CreatedAt).Desc(), nil
	}

	name, desc := strings.CutPrefix(sort, "-")

	field, ok := userSorts[name]
	if !ok {
		return ant.Sort{}, fmt.Errorf("%w: cannot sort by %q", errBadRequest, name)
	}

	if desc {
		return field.Desc(), nil
	}

	return field.Asc(), nil
}

// userInput is what a client sets on a user, new or replaced. The key and the
// timestamps come from the server.
type userInput struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// user returns the row the client described.
func (in userInput) user() *models.User {
	return &models.User{
		Name:  strings.TrimSpace(in.Name),
		Email: strings.ToLower(strings.TrimSpace(in.Email)),
	}
}

// createUser answers POST /users. A rule that fails is a 422 naming the field,
// and an email already taken is the unique index's violation, a 409.
func createUser(w http.ResponseWriter, r *http.Request) {
	var in userInput
	if err := decode(w, r, &in); err != nil {
		writeError(w, r, err)

		return
	}

	user := in.user()

	if err := Session(r.Context()).Users.Insert(r.Context(), user); err != nil {
		writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusCreated, user)
}

// replaceUser answers PUT /users/{id} with the user as it is now stored. The body
// is the whole user, so there is nothing to load first: Update writes every
// column to the row with this key, an empty one too. created_at keeps its value,
// and a key no row has is ant.ErrNotFound, a 404.
func replaceUser(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)

		return
	}

	var in userInput
	if err := decode(w, r, &in); err != nil {
		writeError(w, r, err)

		return
	}

	user := in.user()
	user.ID = id

	if err := Session(r.Context()).Users.Update(r.Context(), user); err != nil {
		writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, user)
}

// getUser answers GET /users/{id} with the user and their posts, in two
// queries however many posts there are.
func getUser(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)

		return
	}

	user, err := Session(r.Context()).Users.
		Include(
			&models.Users.Posts,
			func(q *ant.Query[models.Post]) *ant.Query[models.Post] {
				return q.OrderBy(&models.Posts.ID)
			},
		).
		Find(r.Context(), id)
	if err != nil {
		writeError(w, r, err) // ant.ErrNotFound is a 404

		return
	}

	writeJSON(w, http.StatusOK, user)
}
