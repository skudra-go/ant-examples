package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/models"
)

type registerInput struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (in *registerInput) validate() fieldErrors {
	in.Username = strings.TrimSpace(in.Username)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))

	problems := fieldErrors{}

	problems.check("username", in.Username, ruleRequired)
	problems.check("email", in.Email, ruleRequired, ruleEmail)
	problems.check("password", in.Password, ruleRequired, rulePasswordMin, rulePasswordMax)

	return problems
}

type loginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (in *loginInput) validate() fieldErrors {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))

	problems := fieldErrors{}

	problems.check("email", in.Email, ruleRequired, ruleEmail)
	problems.check("password", in.Password, ruleRequired)

	return problems
}

// updateUserInput has an optional field for each one the spec lets a client
// change. A field that is absent stays as it is.
type updateUserInput struct {
	Username optional[string] `json:"username"`
	Email    optional[string] `json:"email"`
	Password optional[string] `json:"password"`
	Bio      optional[string] `json:"bio"`
	Image    optional[string] `json:"image"`
}

func (in *updateUserInput) validate() fieldErrors {
	if in.Username.Set && !in.Username.Null {
		in.Username.Value = strings.TrimSpace(in.Username.Value)
	}

	if in.Email.Set && !in.Email.Null {
		in.Email.Value = strings.ToLower(strings.TrimSpace(in.Email.Value))
	}

	problems := fieldErrors{}

	problems.checkOptional("username", in.Username, ruleRequired)
	problems.checkOptional("email", in.Email, ruleRequired, ruleEmail)
	problems.checkOptional("password", in.Password, ruleRequired, rulePasswordMin, rulePasswordMax)

	if !in.Username.Set && !in.Email.Set && !in.Password.Set && !in.Bio.Set && !in.Image.Set {
		problems.add("user", "must include at least one field")
	}

	return problems
}

// respondUser writes {"user": ...} with a fresh token.
func (s *Server) respondUser(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	user *models.User,
) error {
	token, err := s.issueToken(user)
	if err != nil {
		return err
	}

	writeJSON(w, r, status, map[string]any{"user": newUserView(user, token)})

	return nil
}

// takenFields reports which of username and email another user already has.
// The unique indexes are what keeps the data right: this only names the field
// for the client, which a constraint error cannot do portably.
func takenFields(r *http.Request, exceptID int64, username, email string) (fieldErrors, error) {
	ctx, db := r.Context(), dbOf(r)
	taken := fieldErrors{}

	if username != "" {
		exists, err := db.Users.
			Where(
				ant.Eq(&models.Users.Username, username),
				ant.Ne(&models.Users.ID, exceptID),
			).
			Exists(ctx)
		if err != nil {
			return nil, err
		}

		if exists {
			taken.add("username", "has already been taken")
		}
	}

	if email != "" {
		exists, err := db.Users.
			Where(
				ant.Eq(&models.Users.Email, email),
				ant.Ne(&models.Users.ID, exceptID),
			).
			Exists(ctx)
		if err != nil {
			return nil, err
		}

		if exists {
			taken.add("email", "has already been taken")
		}
	}

	return taken, nil
}

// conflictAfterRace names the field of a unique violation that got past
// takenFields, because another request won the race. If it cannot tell, the
// answer is still a 409.
func conflictAfterRace(r *http.Request, exceptID int64, username, email string) error {
	taken, err := takenFields(r, exceptID, username, email)
	if err != nil {
		return err
	}

	if len(taken) == 0 {
		taken.add("user", "has already been taken")
	}

	return conflict(taken)
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[registerInput](w, r, "user")
	if err != nil {
		return err
	}

	problems := in.validate()
	if len(problems) > 0 {
		return invalid(problems)
	}

	taken, err := takenFields(r, 0, in.Username, in.Email)
	if err != nil {
		return err
	}

	if len(taken) > 0 {
		return conflict(taken)
	}

	hash, err := hashPassword(in.Password)
	if err != nil {
		return err
	}

	ctx, db := r.Context(), dbOf(r)

	user := &models.User{
		Username:     in.Username,
		Email:        in.Email,
		PasswordHash: hash,
	}

	err = ant.Add(ctx, db, user)
	if err != nil {
		return err
	}

	// SaveChanges runs the insert in a transaction of its own, and fills in
	// user.ID and the timestamps.
	err = db.SaveChanges(ctx)
	if ant.IsUniqueViolation(err) {
		return conflictAfterRace(r, 0, in.Username, in.Email)
	}

	if err != nil {
		return err
	}

	return s.respondUser(w, r, http.StatusCreated, user)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[loginInput](w, r, "user")
	if err != nil {
		return err
	}

	problems := in.validate()
	if len(problems) > 0 {
		return invalid(problems)
	}

	user, err := dbOf(r).Users.
		NoTracking().
		Where(ant.Eq(&models.Users.Email, in.Email)).
		Single(r.Context())
	if errors.Is(err, ant.ErrNotFound) {
		// Same answer, and about the same time, as a wrong password.
		_ = bcrypt.CompareHashAndPassword(dummyHash(), []byte(in.Password))

		return unauthorized("credentials", "invalid")
	}

	if err != nil {
		return err
	}

	err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Password))
	if err != nil {
		return unauthorized("credentials", "invalid")
	}

	return s.respondUser(w, r, http.StatusOK, user)
}

func (s *Server) currentUser(w http.ResponseWriter, r *http.Request) error {
	return s.respondUser(w, r, http.StatusOK, userOf(r))
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[updateUserInput](w, r, "user")
	if err != nil {
		return err
	}

	problems := in.validate()
	if len(problems) > 0 {
		return invalid(problems)
	}

	// The user was loaded by the session in the auth check, so assigning to its
	// fields is the update: SaveChanges writes the columns that changed.
	user := userOf(r)

	if in.Username.Set {
		user.Username = in.Username.Value
	}

	if in.Email.Set {
		user.Email = in.Email.Value
	}

	if in.Password.Set {
		hash, err := hashPassword(in.Password.Value)
		if err != nil {
			return err
		}

		user.PasswordHash = hash
	}

	if in.Bio.Set {
		user.Bio = nilIfNull(in.Bio)
	}

	if in.Image.Set {
		user.Image = nilIfNull(in.Image)
	}

	taken, err := takenFields(r, user.ID, user.Username, user.Email)
	if err != nil {
		return err
	}

	if len(taken) > 0 {
		return conflict(taken)
	}

	ctx := r.Context()

	err = dbOf(r).SaveChanges(ctx)
	if ant.IsUniqueViolation(err) {
		return conflictAfterRace(r, user.ID, user.Username, user.Email)
	}

	if err != nil {
		return err
	}

	return s.respondUser(w, r, http.StatusOK, user)
}

// nilIfNull turns a JSON null or an empty string into a NULL column, as the
// spec asks for bio and image, and any other value into a pointer to a copy.
func nilIfNull(value optional[string]) *string {
	if value.Null || value.Value == "" {
		return nil
	}

	text := value.Value

	return &text
}
