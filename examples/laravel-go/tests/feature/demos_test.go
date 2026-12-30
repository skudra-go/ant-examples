package feature_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/skudra-go/ant"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/antlaravel"
	"app/models"
	"app/tests"
)

// page is the JSON both sides answer the list with: Laravel's paginator.
type page struct {
	Data        []models.Post `json:"data"`
	Total       int           `json:"total"`
	PerPage     int           `json:"per_page"`
	CurrentPage int           `json:"current_page"`
	LastPage    int           `json:"last_page"`
	From        int           `json:"from"`
	To          int           `json:"to"`
}

// sameInstant compares times as moments: Laravel reads a timestamptz column
// in the server's time zone and ant reads it in UTC (FINDINGS.md).
var sameInstant = cmp.Comparer(func(a, b time.Time) bool { return a.Equal(b) })

func TestBothSidesAnswerWithTheSameJSON(t *testing.T) {
	client, fixture := tests.NewSeeded(t)

	t.Run("list", func(t *testing.T) {
		withModel := client.GetJSON("/api/model/posts?min_votes=10").AssertOK()
		withAnt := client.GetJSON("/api/ant/posts?min_votes=10").AssertOK()

		if diff := cmp.Diff(withModel.JSON[page](), withAnt.JSON[page](), sameInstant); diff != "" {
			t.Errorf("model (-) and ant (+) differ:\n%s", diff)
		}

		if diff := cmp.Diff(keys(withModel.JSON[any]()), keys(withAnt.JSON[any]())); diff != "" {
			t.Errorf("their JSON keys differ:\n%s", diff)
		}
	})

	t.Run("show", func(t *testing.T) {
		path := fmt.Sprintf("/posts/%d", fixture.Posts[0].ID)
		withModel := client.GetJSON("/api/model" + path).AssertOK()
		withAnt := client.GetJSON("/api/ant" + path).AssertOK()

		if diff := cmp.Diff(
			withModel.JSON[models.Post](),
			withAnt.JSON[models.Post](),
			sameInstant,
		); diff != "" {
			t.Errorf("model (-) and ant (+) differ:\n%s", diff)
		}

		if diff := cmp.Diff(keys(withModel.JSON[any]()), keys(withAnt.JSON[any]())); diff != "" {
			t.Errorf("their JSON keys differ:\n%s", diff)
		}
	})
}

// keys lists every key path in a decoded JSON value, such as
// data.comments.body, so that two bodies can be compared by shape.
func keys(v any) []string {
	set := map[string]bool{}

	var walk func(prefix string, v any)

	walk = func(prefix string, v any) {
		switch v := v.(type) {
		case map[string]any:
			for key, value := range v {
				set[prefix+key] = true
				walk(prefix+key+".", value)
			}
		case []any:
			for _, value := range v {
				walk(prefix, value)
			}
		}
	}

	walk("", v)

	return slices.Sorted(maps.Keys(set))
}

func TestPartialUpdateSQL(t *testing.T) {
	queries := &tests.Queries{}
	client, fixture := tests.NewSeeded(t, tests.RecordSQL(queries))

	// Two posts: the model side's update holds its row lock until the test's
	// transaction ends, and ant, outside that transaction, would wait for it.
	hello, quiet := fixture.Posts[0], fixture.Posts[2]

	queries.Reset()

	client.PatchJSON(fmt.Sprintf("/api/model/posts/%d", hello.ID), map[string]any{"title": "Renamed"}).
		AssertOK()

	withUpdate := only(t, updates(queries.Laravel))

	queries.Reset()

	client.PatchJSON(fmt.Sprintf("/api/ant/posts/%d", quiet.ID), map[string]any{"title": "Renamed"}).
		AssertOK()

	withAnt := only(t, updates(queries.Ant))

	// model.Save, for a struct whose fields were changed in place, as ant's
	// handler changes post.Title.
	queries.Reset()

	post, err := model.Find[models.Post](client.Context(), hello.ID)
	if err != nil {
		t.Fatal(err)
	}

	post.Title = "Saved"

	if err := model.Save(client.Context(), &post); err != nil {
		t.Fatal(err)
	}

	withSave := only(t, updates(queries.Laravel))

	t.Logf("model.Update: %s", withUpdate)
	t.Logf("model.Save:   %s", withSave)
	t.Logf("SaveChanges:  %s", withAnt)

	for _, statement := range []string{withUpdate, withAnt} {
		if !strings.Contains(statement, `"title"`) || strings.Contains(statement, `"body"`) {
			t.Errorf("want title set and body left alone: %s", statement)
		}
	}

	if !strings.Contains(withSave, `"body"`) || !strings.Contains(withSave, `"votes"`) {
		t.Errorf("want model.Save to write every column: %s", withSave)
	}
}

func updates(statements []string) []string {
	var out []string

	for _, s := range statements {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), "update") {
			out = append(out, s)
		}
	}

	return out
}

func only(t *testing.T, statements []string) string {
	t.Helper()

	if len(statements) != 1 {
		t.Fatalf("want one statement, got %d: %q", len(statements), statements)
	}

	return statements[0]
}

func TestEagerLoadingQueryCount(t *testing.T) {
	queries := &tests.Queries{}
	client, _ := tests.NewSeeded(t, tests.RecordSQL(queries))

	queries.Reset()
	client.GetJSON("/api/model/posts?min_votes=10").AssertOK()

	withModel, _ := queries.Selects()

	queries.Reset()
	client.GetJSON("/api/ant/posts?min_votes=10").AssertOK()

	_, withAnt := queries.Selects()

	for i, s := range withModel {
		t.Logf("model %d: %s", i+1, s)
	}

	for i, s := range withAnt {
		t.Logf("ant   %d: %s", i+1, s)
	}

	// The page, the authors and the comments, however many posts. model counts the
	// posts too. ant counts only when the page is full: this one isn't, so it is the
	// last, and its rows give the total.
	if len(withModel) != 4 || len(withAnt) != 3 {
		t.Errorf(
			"want 4 queries with model and 3 with ant, got %d and %d",
			len(withModel),
			len(withAnt),
		)
	}
}

func TestMisspelledColumnsPanicWithModel(t *testing.T) {
	client := tests.New(t)

	for name, query := range map[string]func(){
		"column": func() {
			_, _ = model.Query[models.Post]().WhereGe("vots", 10).Get(client.Context())
		},
		"relation": func() {
			_, _ = model.Query[models.Post]().With("coments").Get(client.Context())
		},
	} {
		t.Run(name, func(t *testing.T) {
			message := panicOf(query)
			t.Logf("panic: %s", message)

			if !strings.Contains(message, "has no") {
				t.Errorf("want a panic that names the typo, got %q", message)
			}
		})
	}
}

func panicOf(f func()) (message string) {
	defer func() {
		message = fmt.Sprint(recover())
	}()

	f()

	return "no panic"
}

func TestMisspelledColumnsDoNotCompileWithAnt(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go build")
	}

	build := exec.CommandContext(t.Context(), "go", "build", "-tags", "typo", "./typo")
	build.Dir = "../.."

	out, err := build.CombinedOutput()
	if err == nil {
		t.Fatal("want go build -tags typo ./typo to fail")
	}

	t.Logf("go build -tags typo ./typo:\n%s", out)

	for _, want := range []string{"has no field or method Vots", "has no field or method Coments"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("want %q in the compiler's output", want)
		}
	}

	// Laravel's misspellings sit in the same file and compile: the only
	// errors are ant's.
	if strings.Count(string(out), "typo.go:") != 2 {
		t.Errorf("want exactly ant's two lines to fail")
	}
}

// TestAntJoinsLaravelTransactions writes with both libraries in one
// db.Transaction, and its rollback undoes both.
func TestAntJoinsLaravelTransactions(t *testing.T) {
	client, fixture := tests.NewSeeded(t)
	author := fixture.Users[0]
	rollBack := errors.New("roll back")

	err := db.Transaction(client.Context(), func(ctx context.Context) error {
		err := model.Create(ctx, &models.Post{UserID: author.ID, Title: "by model", Body: "-"})
		if err != nil {
			return err
		}

		err = antlaravel.DB[models.AppDB](ctx).Posts.Insert(
			ctx,
			&models.Post{UserID: author.ID, Title: "by ant", Body: "-"},
		)
		if err != nil {
			return err
		}

		// Both rows are there for both libraries until the transaction ends.
		n, err := antlaravel.DB[models.AppDB](ctx).Posts.
			Where(ant.StartsWith(&models.Posts.Title, "by ")).
			Count(ctx)
		if err != nil {
			return err
		}

		if n != 2 {
			t.Errorf("ant sees %d of the transaction's 2 posts", n)
		}

		return rollBack
	})
	if !errors.Is(err, rollBack) {
		t.Fatalf("want the transaction to roll back, got %v", err)
	}

	client.AssertDatabaseMissing("posts", db.Values{"title": "by model"})
	client.AssertDatabaseMissing("posts", db.Values{"title": "by ant"})
}

// TestAntSavepointsInLaravelTransactions rolls back an ant Tx and a failed
// SaveChanges inside a db.Transaction, which then goes on with both libraries.
// The test's own transaction, where Laravel guards each statement with a
// savepoint, is one case, and a db.Transaction in it is the other.
func TestAntSavepointsInLaravelTransactions(t *testing.T) {
	check := func(t *testing.T, ctx context.Context, author *models.User) {
		t.Helper()

		antDB := antlaravel.DB[models.AppDB](ctx)
		rollBack := errors.New("roll back")

		err := antDB.Tx(ctx, func(tx *models.AppDB) error {
			if err := tx.Posts.Insert(
				ctx,
				&models.Post{UserID: author.ID, Title: "undone", Body: "-"},
			); err != nil {
				return err
			}

			return rollBack
		})
		if !errors.Is(err, rollBack) {
			t.Fatalf("want ant's Tx to roll back, got %v", err)
		}

		orphan := &models.Post{UserID: -1, Title: "orphan", Body: "-"}

		if err := ant.Add(ctx, antDB, orphan); err != nil {
			t.Fatal(err)
		}

		if err := antDB.SaveChanges(ctx); !ant.IsForeignKeyViolation(err) {
			t.Fatalf("want a foreign key violation, got %v", err)
		}

		if err := ant.Detach(ctx, antDB, orphan); err != nil {
			t.Fatal(err)
		}

		if err := model.Create(
			ctx,
			&models.Post{UserID: author.ID, Title: "by model", Body: "-"},
		); err != nil {
			t.Fatal(err)
		}

		if err := antDB.Posts.Insert(
			ctx,
			&models.Post{UserID: author.ID, Title: "by ant", Body: "-"},
		); err != nil {
			t.Fatal(err)
		}
	}

	assert := func(client *laraveltest.Client) {
		client.AssertDatabaseHas("posts", db.Values{"title": "by model"})
		client.AssertDatabaseHas("posts", db.Values{"title": "by ant"})
		client.AssertDatabaseMissing("posts", db.Values{"title": "undone"})
		client.AssertDatabaseMissing("posts", db.Values{"title": "orphan"})
	}

	t.Run("in the test's transaction", func(t *testing.T) {
		client, fixture := tests.NewSeeded(t)
		check(t, client.Context(), fixture.Users[0])
		assert(client)
	})

	t.Run("in a db.Transaction", func(t *testing.T) {
		client, fixture := tests.NewSeeded(t)

		err := db.Transaction(client.Context(), func(ctx context.Context) error {
			check(t, ctx, fixture.Users[0])

			return nil
		})
		if err != nil {
			t.Fatal(err)
		}

		assert(client)
	})
}
