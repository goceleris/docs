// Package concepts holds the examples of the core concepts page.
package concepts

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/goceleris/celeris"
)

// Lifecycle is the first snippet.
// docs:start lifecycle
func Lifecycle(ctx context.Context, cleanup func()) error {
	s := celeris.New(celeris.Config{Addr: ":8080"})

	s.Use(logSlow)                // middleware first
	s.GET("/users/:id", showUser) // then routes
	s.OnShutdown(func(context.Context) {
		cleanup() // close what the handlers use
	})

	return s.StartWithContext(ctx) // blocks until ctx is cancelled
}

// docs:end lifecycle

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
	if c.Header("Authorization") != "Bearer secret" {
		return c.AbortWithStatus(401)
	}
	return nil // the chain goes on
}

// docs:end middleware

// Chain registers a route behind the two middlewares.
// docs:start chain
func Chain(s *celeris.Server) {
	s.Use(logSlow, requireToken) // in this order
	s.GET("/", func(c *celeris.Context) error {
		return c.String(200, "ok")
	})
}

// docs:end chain

// Values passes a value from middleware to a handler.
// docs:start values
func Values(s *celeris.Server) {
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
}

// docs:end values

// Background hands request data to a goroutine.
// docs:start background
func Background(s *celeris.Server, audit func(name string, body []byte)) {
	s.POST("/users/:name", func(c *celeris.Context) error {
		name := strings.Clone(c.Param("name"))
		body := c.BodyCopy()
		go audit(name, body) // copies, so safe to keep
		return c.NoContent(202)
	})
}

// docs:end background

// Keep reads the request after the handler has returned.
// docs:start copy
func Keep(s *celeris.Server, audit func(r *celeris.RequestCopy, body []byte)) {
	s.POST("/users/:name", func(c *celeris.Context) error {
		r := c.Copy()
		body := c.BodyCopy() // a copy does not hold the body
		go audit(r, body)
		return c.NoContent(202)
	})
}

// docs:end copy

// Later writes after the handler has returned.
// docs:start detach
func Later(s *celeris.Server) {
	s.GET("/ticks", func(c *celeris.Context) error {
		sw := c.StreamWriter()
		if sw == nil { // a middleware is buffering the response
			return celeris.NewHTTPError(500, "cannot stream here")
		}
		done := c.Detach() // the context is yours until you call done
		send := func() {
			defer done()
			defer sw.Close()
			headers := [][2]string{{"content-type", "text/plain"}}
			if sw.WriteHeader(200, headers) != nil {
				return
			}
			for i := range 3 {
				if _, err := fmt.Fprintln(sw, "tick", i); err != nil {
					return // the client has gone
				}
			}
		}
		if c.EngineSupportsAsyncDetach() {
			go send() // the handler returns, the writes go on
		} else {
			send() // Std and HTTP/2 end the response with the handler
		}
		return nil
	}).Async()
}

// docs:end detach

// Blocking marks a route that waits.
// docs:start blocking
func Blocking(s *celeris.Server, query func() (string, error)) {
	s.GET("/report", func(c *celeris.Context) error {
		report, err := query() // waits for the database
		if err != nil {
			return err
		}
		return c.String(200, "%s", report)
	}).Async()
}

// docs:end blocking
