// docs:start program
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/goceleris/celeris"
)

func main() {
	s := celeris.New(celeris.Config{Addr: ":8080"})

	s.GET("/hello", func(c *celeris.Context) error {
		return c.String(200, "Hello, World!")
	})

	// docs:start route
	// In main, before the server starts:
	s.GET("/users/:id", func(c *celeris.Context) error {
		id, err := c.ParamInt("id")
		if err != nil {
			return celeris.NewHTTPError(400, "id must be a number")
		}
		return c.JSON(200, map[string]int{"id": id})
	})
	// docs:end route

	ctx, stop := signal.NotifyContext(context.Background(),
		os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := s.StartWithContext(ctx); err != nil {
		log.Fatal(err)
	}
}

// docs:end program
