package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/playground/models"
)

type UserService struct {
	db *models.DB
}

func NewUserService(db *models.DB) *UserService {
	return &UserService{db: db}
}

// NewUser is what a client may set when it signs up. Decoding the body into
// models.User instead would let it set id, createdAt and updatedAt, which an
// insert writes as given.
type NewUser struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// ListUsers returns one page of users by name. ant.Page encodes as
// {"items":[...],"total":n,"number":1,"size":20}.
func (s *UserService) ListUsers(
	ctx context.Context,
	number int,
	size int,
) (*ant.Page[models.User], error) {
	return s.db.Users.
		OrderBy(&models.Users.Name).
		Page(ctx, number, size)
}

func (s *UserService) GetUserByID(ctx context.Context, id uuid.UUID) (*models.User, error) {
	user, err := s.db.Users.Find(ctx, id)

	return user, notFound(err, "user")
}

// usersEmailKey is the unique constraint ant gave users.email. Comparing with it,
// rather than asking for any unique violation, keeps a second unique column from
// being reported as a taken email.
const usersEmailKey = "users_email_key"

// CreateUser inserts a user. A failed field rule comes back as ant's joined
// validation errors (see FieldErrors), and a taken email as ErrConflict.
//
// It inserts and lets the unique index decide, rather than look the email up
// first: two requests can both find no user and both insert, and only the index
// catches the second.
//
// The email is normalized here, before the write, because field rules run
// before BeforeInsert: " ann@example.com" fails validate.Email before User's
// hook could trim it.
func (s *UserService) CreateUser(ctx context.Context, in NewUser) (*models.User, error) {
	user := &models.User{
		Name:  strings.TrimSpace(in.Name),
		Email: models.NormalizeEmail(in.Email),
	}

	err := s.db.Users.Insert(ctx, user)
	if ant.ConstraintName(err) == usersEmailKey {
		return nil, fmt.Errorf("email %s: %w", user.Email, ErrConflict)
	}

	if err != nil {
		return nil, err
	}

	return user, nil
}

// ImportUsers inserts many users in one statement per thousand rows.
//
// InsertMany fills the keys and checks the model's rules before it sends
// anything, so one bad row refuses the whole import, and the error names it. It
// runs no hooks, so the emails are lowered here.
func (s *UserService) ImportUsers(ctx context.Context, in []NewUser) ([]*models.User, error) {
	users := make([]*models.User, len(in))

	for i, u := range in {
		users[i] = &models.User{
			Name:  strings.TrimSpace(u.Name),
			Email: models.NormalizeEmail(u.Email),
		}
	}

	_, err := s.db.Users.InsertMany(ctx, users)
	if ant.ConstraintName(err) == usersEmailKey {
		return nil, fmt.Errorf("an email is taken: %w", ErrConflict)
	}

	if err != nil {
		return nil, err
	}

	return users, nil
}
