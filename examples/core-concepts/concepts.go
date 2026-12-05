// Package concepts holds the examples of the core concepts page.
package concepts

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/goceleris/celeris"
)

// Lifecycle is the first snippet.
func Lifecycle(ctx context.Context, cleanup func()) error {
	// docs:start lifecycle
	s := celeris.New(celeris.Config{Addr: ":8080"})

	s.Use(logSlow)                // middleware first
	s.GET("/users/:id", showUser) // then routes
	s.OnShutdown(func(context.Context) {
		cleanup() // close what the handlers use
	})

	err := s.StartWithContext(ctx) // blocks until ctx is cancelled
	// docs:end lifecycle
	return err
}

func showUser(c *celeris.Context) error { return c.String(200, "%s", c.Param("id")) }

// docs:start middleware
func logSlow(c *celeris.Context) error {
	start := time.Now()
	err := c.Next() // the rest of the chain
	if d := time.Since(start); d > time.Second {
		log.Println(c.Method(), c.FullPath(), d)
	}
	return err
}

func requireToken(c *celeris.Context) error {
	if c.Header("authorization") != "Bearer secret" {
		return c.AbortWithStatus(401)
	}
	return nil // nothing written: the chain goes on
}

// docs:end middleware

// Chain registers a route behind the two middlewares.
func Chain(s *celeris.Server) {
	// docs:start chain
	s.Use(logSlow, requireToken) // in this order
	s.GET("/", func(c *celeris.Context) error {
		return c.String(200, "ok")
	})
	// docs:end chain
}

// Values passes a value from middleware to a handler.
func Values(s *celeris.Server) {
	// docs:start values
	s.Use(func(c *celeris.Context) error {
		c.Set("tenant", "acme")
		return c.Next()
	})
	s.GET("/tenant", func(c *celeris.Context) error {
		tenant, ok := c.Get("tenant")
		if !ok {
			return celeris.NewHTTPError(500, "no tenant")
		}
		return c.String(200, "%v", tenant)
	})
	// docs:end values
}

// Background hands request data to a goroutine.
func Background(s *celeris.Server, audit func(name string, body []byte)) {
	// docs:start background
	s.POST("/users/:name", func(c *celeris.Context) error {
		name := strings.Clone(c.Param("name"))
		body := c.BodyCopy()
		go audit(name, body) // safe: both are copies
		return c.NoContent(202)
	})
	// docs:end background
}

// Blocking marks a route that waits.
func Blocking(s *celeris.Server, query func() (string, error)) {
	// docs:start blocking
	s.GET("/report", func(c *celeris.Context) error {
		report, err := query() // a database call: it waits
		if err != nil {
			return err
		}
		return c.String(200, "%s", report)
	}).Async()
	// docs:end blocking
}
