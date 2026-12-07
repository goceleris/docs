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

// docs:start guard

func requireKey(c *celeris.Context) error {
	if c.Header("x-key") == "" {
		return celeris.NewHTTPError(401, "key missing") // Next is not called
	}
	return c.Next()
}

// docs:end guard

// RequireKey is requireKey, for the tests.
var RequireKey = requireKey

// docs:start data

func tenant(c *celeris.Context) error {
	c.SetString("tenant", c.Header("x-tenant"))
	return c.Next()
}

func items(c *celeris.Context) error {
	name, ok := c.GetString("tenant") // ok is false when nothing was set
	if !ok || name == "" {
		return celeris.NewHTTPError(400, "tenant missing")
	}
	return c.String(200, "%s", name)
}

// docs:end data

// Tenant and Items are tenant and items, for the tests.
var (
	Tenant = tenant
	Items  = items
)

// Register is register, for the tests.
var Register = register
