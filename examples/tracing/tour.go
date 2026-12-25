package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// tour sends one request of each kind to the running server, and prints where its
// trace is.
func tour(ctx context.Context) error {
	stops := []struct{ what, method, path, body string }{
		{"one order, with what belongs to it", "GET", "/orders/1", ""},
		{"ten orders, the same way", "GET", "/orders", ""},
		{"the same ten, with queries in a loop", "GET", "/orders/slow", ""},
		{
			"a checkout, in a transaction",
			"POST",
			"/orders",
			`{"customerId":1,"items":[{"productId":3,"quantity":2},{"productId":1,"quantity":1}]}`,
		},
		{
			"a checkout that is rolled back",
			"POST",
			"/orders",
			`{"customerId":1,"items":[{"productId":1,"quantity":1},{"productId":4,"quantity":1}]}`,
		},
		{
			"an email that is taken",
			"POST",
			"/customers",
			`{"name":"Ann","email":"Ann@example.com"}`,
		},
	}

	for _, s := range stops {
		req, err := http.NewRequestWithContext(
			ctx,
			s.method,
			"http://"+address+s.path,
			strings.NewReader(s.body),
		)
		if err != nil {
			return err
		}

		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return fmt.Errorf("is the server running? %w", err)
		}

		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()

		fmt.Printf(
			"%-36s  %-4s %-12s  %d  http://localhost:16686/trace/%s\n",
			s.what,
			s.method,
			s.path,
			res.StatusCode,
			res.Header.Get("Trace-Id"),
		)
	}

	return nil
}
