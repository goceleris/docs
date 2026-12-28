// Package security holds the examples of the security middleware page.
package security

import (
	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/cors"
	"github.com/goceleris/celeris/middleware/csrf"
	"github.com/goceleris/celeris/middleware/secure"
)

// docs:start secure

func headers(s *celeris.Server) {
	s.Use(secure.New(secure.Config{
		ContentSecurityPolicy: "default-src 'self'",
		XFrameOptions:         "DENY",
	}))
}

// docs:end secure

// docs:start cors

func crossOrigin(s *celeris.Server) {
	s.Use(cors.New(cors.Config{
		AllowOrigins: []string{"https://app.example.com"},
		AllowMethods: []string{"GET", "POST"},
		MaxAge:       600,
	}))
}

// docs:end cors

// docs:start csrf

func forms(s *celeris.Server) {
	s.Use(csrf.New(csrf.Config{CookieSecure: true}))
	s.GET("/form", func(c *celeris.Context) error {
		return c.String(200, "%s", csrf.TokenFromContext(c))
	})
	s.POST("/form", func(c *celeris.Context) error {
		return c.String(200, "saved")
	})
}

// docs:end csrf

// The functions above, for the tests.
var (
	Headers     = headers
	CrossOrigin = crossOrigin
	Forms       = forms
)
