package antlaravel_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/skudra-go/ant"
	"go.laravel.com/web"

	"app/antlaravel"
)

func TestHTTPErrorGivesAntsErrorsTheirStatus(t *testing.T) {
	other := errors.New("connection refused")

	for _, test := range []struct {
		err  error
		want int
	}{
		{ant.ErrNotFound, http.StatusNotFound},
		{fmt.Errorf("loading post 7: %w", ant.ErrNotFound), http.StatusNotFound},
		{ant.ErrConcurrency, http.StatusConflict},
		{ant.ErrPaging, http.StatusUnprocessableEntity},
		{other, http.StatusInternalServerError},
	} {
		t.Run(test.err.Error(), func(t *testing.T) {
			got := antlaravel.HTTPError(test.err)

			if status := web.StatusOf(got); status != test.want {
				t.Errorf("status %d, want %d", status, test.want)
			}

			if !errors.Is(got, test.err) {
				t.Error("the error no longer wraps ant's")
			}
		})
	}

	if got := antlaravel.HTTPError(other); got != other {
		t.Error("an error ant has no status for should come back as it is")
	}
}

func TestMigrationsNameAntsFilesTheLaravelWay(t *testing.T) {
	files := fstest.MapFS{
		"versions/20261206025548_create_posts.up.sql": {Data: []byte("CREATE TABLE a (id int);")},
		"versions/20270101000000_add_slug.up.sql":     {Data: []byte("ALTER TABLE a ADD b int;")},
	}

	migrations, err := antlaravel.Migrations(files)
	if err != nil {
		t.Fatal(err)
	}

	var names []string

	for _, m := range migrations {
		names = append(names, m.Name)

		if m.Run == nil {
			t.Errorf("%s has nothing to run", m.Name)
		}
	}

	want := "2026_12_06_025548_create_posts 2027_01_01_000000_add_slug"
	if got := strings.Join(names, " "); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestMigrationsRefuseWhatLaravelCannotRun(t *testing.T) {
	for name, test := range map[string]struct {
		want  string
		files fstest.MapFS
	}{
		"a version that is no timestamp": {"migrate.Timestamped", fstest.MapFS{
			"versions/0001_create_posts.up.sql": {Data: []byte("CREATE TABLE a (id int);")},
		}},
		"a directive": {"directives", fstest.MapFS{
			"versions/20261206025548_index.up.sql": {
				Data: []byte("-- ant:no-transaction\nCREATE INDEX CONCURRENTLY i ON a (id);"),
			},
		}},
		"a repeatable migration": {"repeatable", fstest.MapFS{
			"versions/20261206025548_create_posts.up.sql": {Data: []byte("CREATE TABLE a (id int);")},
			"code/views.sql": {Data: []byte("CREATE OR REPLACE VIEW v AS SELECT 1;")},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := antlaravel.Migrations(test.files)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %v, want an error about %s", err, test.want)
			}
		})
	}
}
