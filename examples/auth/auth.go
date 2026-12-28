// Package auth holds the examples of the authentication page.
package auth

// docs:start imports

import (
	"context"
	"crypto/rsa"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/basicauth"
	"github.com/goceleris/celeris/middleware/jwt"
	"github.com/goceleris/celeris/middleware/keyauth"
	"github.com/goceleris/celeris/middleware/session"
)

// docs:end imports

// docs:start basic

// hash is the stored result of basicauth.HashPasswordPBKDF2.
func basic(s *celeris.Server, hash string) {
	s.Use(basicauth.New(basicauth.Config{
		HashedUsers: map[string]string{"alice": hash},
		Realm:       "admin",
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

// docs:start typed

type userClaims struct {
	jwt.RegisteredClaims
	Role string `json:"role"`
}

func typed(s *celeris.Server, key *rsa.PublicKey) {
	s.Use(jwt.New(jwt.Config{
		SigningKey:    key,
		SigningMethod: jwt.SigningMethodRS256,
		ClaimsFactory: func() jwt.Claims { return &userClaims{} },
		ParseOptions: []jwt.ParserOption{
			jwt.WithIssuer("https://auth.example"),
			jwt.WithAudience("api"),
		},
	}))
	s.GET("/role", func(c *celeris.Context) error {
		claims, ok := jwt.ClaimsFromContext[*userClaims](c)
		if !ok {
			return celeris.NewHTTPError(500, "no claims")
		}
		return c.String(200, "%s %s", claims.Subject, claims.Role)
	})
}

// docs:end typed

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

func sessions(
	s *celeris.Server, secure bool, check func(user, pass string) bool,
) {
	mw, closer := session.NewWithCloser(session.Config{
		CookieSecure: secure, // true behind HTTPS
	})
	s.Use(mw)
	s.OnShutdown(func(context.Context) { _ = closer.Close() })
	s.POST("/login", func(c *celeris.Context) error {
		user := c.FormValue("user")
		if !check(user, c.FormValue("password")) {
			return celeris.NewHTTPError(401, "wrong user or password")
		}
		sess := session.FromContext(c)
		if err := sess.Regenerate(); err != nil { // a new ID at login
			return err
		}
		sess.Set("user", user) // before the response
		return c.NoContent(204)
	})
	s.GET("/me", func(c *celeris.Context) error {
		sess := session.FromContext(c)
		user := sess.GetString("user")
		if user == "" {
			return celeris.NewHTTPError(401, "log in first")
		}
		visits := sess.GetInt("visits") + 1
		sess.Set("visits", visits)
		return c.String(200, "%s %d", user, visits)
	})
	s.POST("/logout", func(c *celeris.Context) error {
		if err := session.FromContext(c).Destroy(); err != nil {
			return err
		}
		return c.NoContent(204)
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
	Typed    = typed
)
