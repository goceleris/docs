// Package middlewareorder holds the example of the middleware overview page.
package middlewareorder

import "github.com/goceleris/celeris"

// docs:start order

func tag(name string, trail *[]string) celeris.HandlerFunc {
	return func(c *celeris.Context) error {
		*trail = append(*trail, name+" in")
		err := c.Next()
		*trail = append(*trail, name+" out")
		return err
	}
}

func register(s *celeris.Server, trail *[]string) {
	s.Pre(tag("pre", trail))
	s.Use(tag("server", trail))
	api := s.Group("/api")
	api.Use(tag("group", trail))
	api.GET("/ping", tag("route", trail), func(c *celeris.Context) error {
		*trail = append(*trail, "handler")
		return c.String(200, "pong")
	})
}

// docs:end order

// Register is register, for the tests.
var Register = register
