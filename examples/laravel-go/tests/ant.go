package tests

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/skudra-go/ant"
	antpostgres "github.com/skudra-go/ant/dialect/postgres"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/antlaravel"
	antfiles "app/database/ant"
	"app/models"
)

// Fixture is rows that ant wrote for one test, in the transaction
// laraveltest.RefreshDatabase gives it, so they go when the test ends.
type Fixture struct {
	Users []*models.User
	Posts []*models.Post
}

// NewSeeded is New with two authors, three posts and three comments written by
// ant. Every client and request of the test sees them.
func NewSeeded(t testing.TB, with ...laraveltest.Option) (*laraveltest.Client, *Fixture) {
	t.Helper()

	client := New(t, with...)
	ctx := client.Context()

	suffix := strings.NewReplacer("/", "-", " ", "-").Replace(t.Name())

	taylor := &models.User{
		Name:     "Taylor",
		Email:    "taylor-" + suffix + "@example.com",
		Password: "-",
	}

	ada := &models.User{
		Name:     "Ada",
		Email:    "ada-" + suffix + "@example.com",
		Password: "-",
	}

	posts := []*models.Post{
		{Title: "Hello", Body: "First", Votes: 12},
		{Title: "Typed columns", Body: "Second", Votes: 30},
		{Title: "Quiet", Body: "Third", Votes: 1},
	}

	err := antlaravel.DB[models.AppDB](ctx).Tx(ctx, func(tx *models.AppDB) error {
		if err := tx.Users.Insert(ctx, taylor, ada); err != nil {
			return err
		}

		posts[0].UserID = taylor.ID
		posts[1].UserID = ada.ID
		posts[2].UserID = taylor.ID

		if err := tx.Posts.Insert(ctx, posts...); err != nil {
			return err
		}

		return tx.Comments.Insert(
			ctx,
			&models.Comment{PostID: posts[0].ID, UserID: ada.ID, Body: "Nice"},
			&models.Comment{PostID: posts[1].ID, UserID: taylor.ID, Body: "Agreed"},
			&models.Comment{PostID: posts[0].ID, UserID: taylor.ID, Body: "Thanks"},
		)
	})
	if err != nil {
		t.Fatal(err)
	}

	return client, &Fixture{
		Users: []*models.User{taylor, ada},
		Posts: posts,
	}
}

// Queries records the SQL that each library sends during a test.
type Queries struct {
	mu      sync.Mutex
	Laravel []string
	Ant     []string
}

// Reset forgets what was recorded so far.
func (q *Queries) Reset() {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.Laravel = nil
	q.Ant = nil
}

// Selects returns the SELECT statements each library sent.
func (q *Queries) Selects() (laravelSelects, antSelects []string) {
	q.mu.Lock()
	defer q.mu.Unlock()

	return selects(q.Laravel), selects(q.Ant)
}

func selects(statements []string) []string {
	var out []string

	for _, s := range statements {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), "select") {
			out = append(out, s)
		}
	}

	return out
}

// RecordSQL is an option for New that records both libraries' statements:
// Laravel's through its QueryListener, and ant's through an interceptor on
// the antlaravel package, which it puts in place of the one that
// bootstrap.Options installs.
func RecordSQL(q *Queries) laraveltest.Option {
	return laraveltest.OptionFunc(func(t testing.TB, options *laravel.Options) {
		options.QueryListener = func(ctx context.Context, e db.ExecutedQuery) {
			q.mu.Lock()
			defer q.mu.Unlock()

			q.Laravel = append(q.Laravel, e.SQL)
		}

		replaced := false

		for i, p := range options.Packages {
			if _, ok := p.(*antlaravel.Package[models.AppDB]); ok {
				options.Packages[i] = antlaravel.New[models.AppDB](
					antpostgres.Dialect,
					antfiles.Files,
					ant.WithInterceptor(recorder{q}),
				)

				replaced = true
			}
		}

		if !replaced {
			t.Fatal(fmt.Errorf("tests: bootstrap.Options installs no antlaravel package"))
		}
	})
}

type recorder struct{ q *Queries }

func (r recorder) Before(ctx context.Context, s *ant.Statement) (context.Context, error) {
	r.q.mu.Lock()
	defer r.q.mu.Unlock()

	r.q.Ant = append(r.q.Ant, s.SQL)

	return ctx, nil
}

func (recorder) After(context.Context, *ant.Statement, ant.Outcome) {}
