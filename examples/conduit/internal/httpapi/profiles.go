package httpapi

import (
	"context"
	"net/http"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/models"
)

// following returns which of the users in only the viewer follows. A nil only
// means every user the viewer follows. An anonymous viewer follows nobody, and
// a nil map reads false for every key.
//
// It loads the viewer's Following relation with a shape that narrows it to
// only, so the join table is read once, however many authors a page has. The
// query does not track: a tracked viewer would have its Following slice
// replaced, and SaveChanges treats a loaded slice as the truth.
func following(
	ctx context.Context,
	db *models.DB,
	viewer *models.User,
	only []int64,
) (map[int64]bool, error) {
	if viewer == nil {
		return nil, nil
	}

	narrow := func(q *ant.Query[models.User]) *ant.Query[models.User] {
		if only == nil {
			return q
		}

		return q.Where(ant.In(&models.Users.ID, only...))
	}

	loaded, err := db.Users.
		NoTracking().
		Include(&models.Users.Following, narrow).
		Find(ctx, viewer.ID)
	if err != nil {
		return nil, err
	}

	followed := make(map[int64]bool, len(loaded.Following))

	for _, user := range loaded.Following {
		followed[user.ID] = true
	}

	return followed, nil
}

// profileOf loads the user a /profiles/{username} path names.
func profileOf(r *http.Request) (*models.User, error) {
	user, err := dbOf(r).Users.
		NoTracking().
		Where(ant.Eq(&models.Users.Username, r.PathValue("username"))).
		Single(r.Context())

	return user, orNotFound(err, "profile")
}

func respondProfile(w http.ResponseWriter, r *http.Request, user *models.User, follows bool) {
	writeJSON(w, r, http.StatusOK, map[string]any{"profile": newProfileView(user, follows)})
}

func (s *Server) getProfile(w http.ResponseWriter, r *http.Request) error {
	user, err := profileOf(r)
	if err != nil {
		return err
	}

	followed, err := following(r.Context(), dbOf(r), userOf(r), []int64{user.ID})
	if err != nil {
		return err
	}

	respondProfile(w, r, user, followed[user.ID])

	return nil
}

func (s *Server) follow(w http.ResponseWriter, r *http.Request) error {
	user, err := profileOf(r)
	if err != nil {
		return err
	}

	viewer := userOf(r)
	if user.ID == viewer.ID {
		return invalid(fieldErrors{"profile": {"can't follow yourself"}})
	}

	// Link writes the join table row now, and skips it when it is there, so
	// following twice is not an error. It does not load the relation.
	err = ant.Link(r.Context(), dbOf(r), viewer, &models.Users.Following, user)
	if err != nil {
		return err
	}

	respondProfile(w, r, user, true)

	return nil
}

func (s *Server) unfollow(w http.ResponseWriter, r *http.Request) error {
	user, err := profileOf(r)
	if err != nil {
		return err
	}

	err = ant.Unlink(r.Context(), dbOf(r), userOf(r), &models.Users.Following, user)
	if err != nil {
		return err
	}

	respondProfile(w, r, user, false)

	return nil
}
