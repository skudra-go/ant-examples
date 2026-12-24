// Command routers serves one small API with the router you name:
//
//	go run . nethttp    # or chi, gin, echo, fiber
package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	fiberv3 "github.com/gofiber/fiber/v3"

	"github.com/skudra-go/ant-examples/examples/routers/chi"
	"github.com/skudra-go/ant-examples/examples/routers/echo"
	"github.com/skudra-go/ant-examples/examples/routers/fiber"
	"github.com/skudra-go/ant-examples/examples/routers/gin"
	"github.com/skudra-go/ant-examples/examples/routers/nethttp"
	"github.com/skudra-go/ant-examples/examples/routers/shop"
)

// handlers are the routers that make an http.Handler. Fiber does not: see serve.
var handlers = map[string]func(*shop.DB) http.Handler{
	"nethttp": nethttp.New,
	"chi":     chi.New,
	"gin":     gin.New,
	"echo":    echo.New,
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) != 1 || args[0] != "fiber" && handlers[args[0]] == nil {
		return errors.New("name a router: nethttp, chi, gin, echo or fiber")
	}

	db, err := shop.Open(ctx, "shop.db")
	if err != nil {
		return err
	}

	defer db.Close()

	ln, err := net.Listen("tcp", "localhost:8080")
	if err != nil {
		return err
	}

	log.Printf("%s listens on http://%s", args[0], ln.Addr())

	return serve(ctx, args[0], db, ln)
}

// serve answers requests with the named router until ctx is canceled, and lets the
// requests that are running then finish.
func serve(ctx context.Context, name string, db *shop.DB, ln net.Listener) error {
	if name == "fiber" {
		return fiber.New(db).Listener(ln, fiberv3.ListenConfig{
			GracefulContext:       ctx,
			DisableStartupMessage: true,
		})
	}

	server := &http.Server{
		Handler:           handlers[name](db),
		ReadHeaderTimeout: 5 * time.Second,
	}

	served := make(chan error, 1)

	go func() { served <- server.Serve(ln) }()

	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}

	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer cancel()

	return server.Shutdown(shutdown)
}
