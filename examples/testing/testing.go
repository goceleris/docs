// Package testing holds the handlers the testing page tests.
package testing

import "github.com/goceleris/celeris"

// docs:start handlers

func greet(c *celeris.Context) error {
	return c.String(200, "hello %s", c.Param("name"))
}

func requireToken(c *celeris.Context) error {
	if c.Header("authorization") != "Bearer good-token" {
		return celeris.ErrUnauthorized
	}
	return c.Next()
}

// docs:end handlers

// The handlers above, for the tests.
var (
	Greet        = greet
	RequireToken = requireToken
)
