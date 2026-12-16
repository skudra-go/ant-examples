package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/conduit/internal/models"
)

type userKey struct{}

// userOf returns the signed-in user, or nil for an anonymous request. The
// user is tracked by the request's session: change it, and SaveChanges writes
// the change.
func userOf(r *http.Request) *models.User {
	user, _ := r.Context().Value(userKey{}).(*models.User)

	return user
}

// authenticate wraps a handler with the token check. The spec sends the token
// as "Authorization: Token <jwt>".
func (s *Server) authenticate(next handlerFunc, required bool) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		token, ok := tokenOf(r)
		if !ok {
			if required {
				return unauthorized("token", "is missing")
			}

			return next(w, r)
		}

		id, err := s.parseToken(token)
		if err != nil {
			return unauthorized("token", "is invalid")
		}

		// Find reads through the request's session, which tracks the user.
		user, err := dbOf(r).Users.Find(r.Context(), id)
		if errors.Is(err, ant.ErrNotFound) {
			return unauthorized("token", "is invalid")
		}

		if err != nil {
			return err
		}

		ctx := context.WithValue(r.Context(), userKey{}, user)

		return next(w, r.WithContext(ctx))
	}
}

// tokenOf reads the Authorization header. "Bearer" is accepted too, for
// clients that cannot send the spec's scheme.
func tokenOf(r *http.Request) (string, bool) {
	scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
	if !found || token == "" {
		return "", false
	}

	if !strings.EqualFold(scheme, "Token") && !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}

	return strings.TrimSpace(token), true
}

func (s *Server) issueToken(user *models.User) (string, error) {
	now := time.Now()

	claims := jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(user.ID, 10),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(s.tokenTTL)),
	}

	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
}

func (s *Server) parseToken(token string) (int64, error) {
	var claims jwt.RegisteredClaims

	_, err := jwt.ParseWithClaims(
		token,
		&claims,
		func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return 0, err
	}

	return strconv.ParseInt(claims.Subject, 10, 64)
}

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)

	return string(hash), err
}

// dummyHash is compared against when the email is unknown, so a login for a
// missing account takes as long as one with a wrong password.
var dummyHash = sync.OnceValue(func() []byte {
	hash, err := bcrypt.GenerateFromPassword([]byte("not a password"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}

	return hash
})
