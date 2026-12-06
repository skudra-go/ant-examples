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
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/antlaravel"
	antfiles "app/database/ant"
	"app/models"
)

// Fixture is rows that ant wrote for one test. ant cannot join the test's
// transaction (see FINDINGS.md), so they are committed, every client and
// request sees them, and Fixture deletes them when the test ends.
type Fixture struct {
	Users []*models.User
	Posts []*models.Post
}

// NewSeeded is New with two authors, three posts and three comments that ant
// committed. It registers their cleanup before New registers the client's, so
// that the rows are deleted after the client's transaction has rolled back
// and let go of its locks.
func NewSeeded(t testing.TB, with ...laraveltest.Option) (*laraveltest.Client, *Fixture) {
	t.Helper()

	var (
		root    *models.AppDB
		fixture = &Fixture{}
		ctx     = context.Background()
	)

	// Registered before New's own cleanup, so it runs after it: once the
	// client's transaction has rolled back and let go of its row locks.
	t.Cleanup(func() {
		if root == nil {
			return
		}

		defer root.Close()

		var ids []int64

		for _, user := range fixture.Users {
			ids = append(ids, user.ID)
		}

		// The users' posts and comments go with them, ON DELETE CASCADE.
		_, err := root.Users.Where(ant.In(&models.Users.ID, ids...)).Delete(ctx)
		if err != nil {
			t.Error(err)
		}
	})

	client := New(t, with...)

	// A pool of its own on the test database: the client closes its pool in
	// its cleanup, before this one runs.
	var err error

	root, err = ant.Open[models.AppDB](
		ctx,
		antpostgres.Dialect,
		config.From(client.Context()).Database.URL,
	)
	if err != nil {
		t.Fatal(err)
	}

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

	err = root.Tx(ctx, func(tx *models.AppDB) error {
		if err := tx.Users.Insert(ctx, taylor, ada); err != nil {
			return err
		}

		fixture.Users = []*models.User{taylor, ada}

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
		fixture.Users = nil

		t.Fatal(err)
	}

	fixture.Posts = posts

	return client, fixture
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
