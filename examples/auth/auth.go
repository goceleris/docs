// Package auth holds the examples of the authentication page.
package auth

import (
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/basicauth"
	"github.com/goceleris/celeris/middleware/jwt"
	"github.com/goceleris/celeris/middleware/keyauth"
	"github.com/goceleris/celeris/middleware/session"
)

// docs:start basic

func basic(s *celeris.Server) {
	s.Use(basicauth.New(basicauth.Config{
		HashedUsers: map[string]string{
			"alice": basicauth.HashPasswordPBKDF2("correct horse"),
		},
		Realm: "admin",
	}))
	s.GET("/me", func(c *celeris.Context) error {
		return c.String(200, "%s", basicauth.UsernameFromContext(c))
	})
}

// docs:end basic

// docs:start key

func keys(s *celeris.Server) {
	s.Use(keyauth.New(keyauth.Config{
		KeyLookup: "header:X-API-Key",
		Validator: keyauth.StaticKeys("key-one", "key-two"),
	}))
	s.GET("/key", func(c *celeris.Context) error {
		return c.String(200, "%s", keyauth.KeyFromContext(c))
	})
}

// docs:end key

// docs:start jwt

func tokens(s *celeris.Server, secret []byte) {
	s.Use(jwt.New(jwt.Config{SigningKey: secret}))
	s.GET("/who", func(c *celeris.Context) error {
		claims, ok := jwt.ClaimsFromContext[jwt.MapClaims](c)
		if !ok {
			return celeris.NewHTTPError(500, "no claims")
		}
		sub, _ := claims["sub"].(string)
		return c.String(200, "%s", sub)
	})
}

// docs:end jwt

// docs:start issue

func issue(secret []byte, subject string) (string, error) {
	claims := jwt.MapClaims{
		"sub": subject,
		"exp": jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}
	return jwt.SignToken(jwt.SigningMethodHS256, claims, secret)
}

// docs:end issue

// docs:start stack

func stacked(s *celeris.Server, secret []byte) {
	ignore := func(*celeris.Context, error) error { return nil }
	hasToken := func(c *celeris.Context) bool {
		return jwt.TokenFromContext(c) != nil
	}
	tokenOrKey := s.Group("/api",
		jwt.New(jwt.Config{
			SigningKey:             secret,
			ContinueOnIgnoredError: true,
			ErrorHandler:           ignore, // a bad token goes on
		}),
		keyauth.New(keyauth.Config{
			Skip:      hasToken, // a token was accepted
			Validator: keyauth.StaticKeys("key-one"),
		}),
	)
	tokenOrKey.GET("/data", func(c *celeris.Context) error {
		return c.String(200, "data")
	})
}

// docs:end stack

// docs:start session

func sessions(s *celeris.Server) {
	s.Use(session.New()) // in memory, idle for 30 minutes at most
	s.POST("/login", func(c *celeris.Context) error {
		sess := session.FromContext(c)
		if err := sess.Regenerate(); err != nil { // a new ID at login
			return err
		}
		sess.Set("user", c.FormValue("user")) // before the response
		return c.NoContent(204)
	})
	s.GET("/me", func(c *celeris.Context) error {
		sess := session.FromContext(c)
		visits := sess.GetInt("visits") + 1
		sess.Set("visits", visits)
		return c.String(200, "%s %d", sess.GetString("user"), visits)
	})
}

// docs:end session

// The functions above, for the tests.
var (
	Basic    = basic
	Keys     = keys
	Tokens   = tokens
	Issue    = issue
	Stacked  = stacked
	Sessions = sessions
)
