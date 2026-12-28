package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/skudra-go/ant"

	"github.com/skudra-go/ant-examples/examples/routers/shop"
)

var routers = []string{"nethttp", "chi", "gin", "echo", "fiber"}

// TestSameAnswers sends the same requests to every router, each on a real listener
// and a database of its own.
func TestSameAnswers(t *testing.T) {
	requests := []struct {
		name, method, path, body string

		status int
		want   map[string]any
	}{
		{
			"create",
			"POST",
			"/books",
			`{"title":"Dune","slug":"dune","stock":3}`,
			http.StatusCreated,
			map[string]any{"id": 1.0, "title": "Dune", "stock": 3.0},
		},
		{
			"get",
			"GET",
			"/books/1",
			"",
			http.StatusOK,
			map[string]any{"slug": "dune", "stock": 3.0},
		},
		{
			"a stock of 0 is saved",
			"PATCH",
			"/books/1",
			`{"stock":0}`,
			http.StatusOK,
			map[string]any{"title": "Dune", "stock": 0.0},
		},
		{
			"the stock is still 0",
			"GET",
			"/books/1",
			"",
			http.StatusOK,
			map[string]any{"title": "Dune", "stock": 0.0},
		},
		{
			"a put replaces the whole book",
			"PUT",
			"/books/1",
			`{"title":"Dune Messiah","slug":"dune-messiah","stock":7}`,
			http.StatusOK,
			map[string]any{
				"id":    1.0,
				"title": "Dune Messiah",
				"slug":  "dune-messiah",
				"stock": 7.0,
			},
		},
		{
			"a put clears what it leaves out",
			"PUT",
			"/books/1",
			`{"title":"Dune","slug":"dune"}`,
			http.StatusOK,
			map[string]any{"title": "Dune", "slug": "dune", "stock": 0.0},
		},
		{
			"the put is stored",
			"GET",
			"/books/1",
			"",
			http.StatusOK,
			map[string]any{"title": "Dune", "slug": "dune", "stock": 0.0},
		},
		{
			"put no such book",
			"PUT",
			"/books/99",
			`{"title":"Dune","slug":"dune-99"}`,
			http.StatusNotFound,
			map[string]any{"error": "not found"},
		},
		{
			"put without a title",
			"PUT",
			"/books/1",
			`{"slug":"dune"}`,
			http.StatusUnprocessableEntity,
			map[string]any{"error": "invalid"},
		},
		{
			"create a second",
			"POST",
			"/books",
			`{"title":"Emma","slug":"emma","stock":1}`,
			http.StatusCreated,
			map[string]any{"slug": "emma"},
		},
		{
			"put a taken slug",
			"PUT",
			"/books/1",
			`{"title":"Dune","slug":"emma"}`,
			http.StatusConflict,
			map[string]any{"error": "already exists"},
		},
		{
			"put what is not JSON",
			"PUT",
			"/books/1",
			`{"title":`,
			http.StatusBadRequest,
			nil,
		},
		{
			"no such book",
			"GET",
			"/books/99",
			"",
			http.StatusNotFound,
			map[string]any{"error": "not found"},
		},
		{
			"patch no such book",
			"PATCH",
			"/books/99",
			`{"stock":1}`,
			http.StatusNotFound,
			map[string]any{"error": "not found"},
		},
		{
			"not an ID",
			"GET",
			"/books/dune",
			"",
			http.StatusBadRequest,
			map[string]any{"error": "bad request"},
		},
		{
			"slug taken",
			"POST",
			"/books",
			`{"title":"Dune II","slug":"dune"}`,
			http.StatusConflict,
			map[string]any{"error": "already exists"},
		},
		{
			"no title",
			"POST",
			"/books",
			`{"slug":"untitled"}`,
			http.StatusUnprocessableEntity,
			map[string]any{"error": "invalid"},
		},
		{
			"stock below 0",
			"PATCH",
			"/books/1",
			`{"stock":-1}`,
			http.StatusUnprocessableEntity,
			map[string]any{"error": "invalid"},
		},
		{
			"create from what is not JSON",
			"POST",
			"/books",
			`{"title":`,
			http.StatusBadRequest,
			nil,
		},
		{
			"patch with what is not JSON",
			"PATCH",
			"/books/1",
			`stock=1`,
			http.StatusBadRequest,
			nil,
		},
		{
			"no such route",
			"GET",
			"/authors",
			"",
			http.StatusNotFound,
			nil,
		},
	}

	for _, router := range routers {
		t.Run(router, func(t *testing.T) {
			url := start(t, router)

			for _, r := range requests {
				status, body := send(t, r.method, url+r.path, r.body)
				if status != r.status {
					t.Errorf("%s: status %d, want %d: %s", r.name, status, r.status, body)
				}

				if r.want == nil {
					continue
				}

				var got map[string]any

				err := json.Unmarshal([]byte(body), &got)
				if err != nil {
					t.Errorf("%s: %v in %q", r.name, err, body)
				}

				for key, want := range r.want {
					if got[key] != want {
						t.Errorf("%s: %s is %v, want %v", r.name, key, got[key], want)
					}
				}
			}
		})
	}
}

// TestClientLeaves shows what happens to a query when its client hangs up. net/http
// cancels the request's context, and the query with it. fasthttp, which Fiber runs
// on, does not, so there only the deadline ends the query.
func TestClientLeaves(t *testing.T) {
	for _, router := range routers {
		t.Run(router, func(t *testing.T) {
			slow := &slowQuery{started: make(chan struct{}), ended: make(chan error, 1)}
			url := start(t, router, ant.WithInterceptor(slow))

			ctx, hangUp := context.WithCancel(t.Context())
			defer hangUp()

			go func() {
				<-slow.started
				hangUp()
			}()

			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url+"/books/1", nil)
			if err != nil {
				t.Fatal(err)
			}

			res, err := http.DefaultClient.Do(req)
			if err == nil {
				_ = res.Body.Close()

				t.Fatal("the request was answered before the client left")
			}

			err = <-slow.ended
			if canceled := err != nil; canceled != (router != "fiber") {
				t.Errorf("the query's context ended with %v", err)
			}
		})
	}
}

// slowQuery holds the first SELECT on books until its context ends, for a second at
// most, and reports how it ended.
type slowQuery struct {
	started chan struct{}
	ended   chan error
}

func (s *slowQuery) Before(ctx context.Context, st *ant.Statement) (context.Context, error) {
	if st.Table != "books" || !strings.HasPrefix(st.SQL, "SELECT") {
		return ctx, nil
	}

	close(s.started)

	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
	}

	s.ended <- ctx.Err()

	return ctx, ctx.Err()
}

func (s *slowQuery) After(context.Context, *ant.Statement, ant.Outcome) {}

// start serves the shop with router on a free port and returns its URL.
func start(t *testing.T, router string, options ...ant.Option) string {
	t.Helper()

	db, err := shop.Open(
		t.Context(),
		filepath.ToSlash(filepath.Join(t.TempDir(), "shop.db")),
		options...)
	if err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(context.Background())
	served := make(chan error, 1)

	go func() { served <- serve(ctx, router, db, ln) }()

	t.Cleanup(func() {
		http.DefaultClient.CloseIdleConnections()
		stop()

		err := <-served
		if err != nil {
			t.Errorf("serve: %v", err)
		}

		err = db.Close()
		if err != nil {
			t.Errorf("close the database: %v", err)
		}
	})

	return "http://" + ln.Addr().String()
}

func send(t *testing.T, method, url, body string) (int, string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	req.Header.Set("Content-Type", "application/json")

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	defer res.Body.Close()

	answer, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}

	return res.StatusCode, string(answer)
}
