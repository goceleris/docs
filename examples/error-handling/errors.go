// Package errorhandling holds the examples of the error handling page.
package errorhandling

import (
	"database/sql"
	"errors"
	"log"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/recovery"
)

type user struct {
	Name string `json:"name"`
}

var errNoRows = sql.ErrNoRows

// Return registers a handler that returns errors.
func Return(s *celeris.Server, find func(id string) (user, error)) {
	// docs:start return
	s.GET("/users/:id", func(c *celeris.Context) error {
		u, err := find(c.Param("id"))
		if errors.Is(err, sql.ErrNoRows) {
			return celeris.NewHTTPError(404, "no such user") // sent to the client
		}
		if err != nil {
			return err // the client gets 500, without the text
		}
		return c.JSON(200, u)
	})
	// docs:end return
}

// Wrap keeps the cause for the layers above.
func Wrap(err error) error {
	// docs:start wrap
	return celeris.NewHTTPError(503, "try again later").WithError(err)
	// docs:end wrap
}

// Central answers every error the chain returns.
func Central(s *celeris.Server) {
	// docs:start central
	s.OnError(func(c *celeris.Context, err error) {
		status, message := 500, "internal error"
		var he *celeris.HTTPError
		if errors.As(err, &he) {
			status, message = he.Code, he.Message
		} else {
			log.Println(c.Method(), c.FullPath(), err)
		}
		if err := c.JSON(status, map[string]string{"error": message}); err != nil {
			log.Println(err)
		}
	})
	// docs:end central
}

// Recover installs the recovery middleware.
func Recover(s *celeris.Server) {
	// docs:start recover
	s.Use(recovery.New())
	// docs:end recover
}

// RecoverWith answers a panic its own way.
func RecoverWith(s *celeris.Server, report func(error)) {
	// docs:start recover-handler
	s.Use(recovery.New(recovery.Config{
		ErrorHandler: func(c *celeris.Context, err error) error {
			report(err) // the panic, as an error
			return c.String(500, "something broke")
		},
	}))
	// docs:end recover-handler
}
