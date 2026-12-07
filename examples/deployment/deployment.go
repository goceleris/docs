// Package deployment holds the examples of the deployment page.
package deployment

import (
	"context"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/healthcheck"
)

// docs:start production

func production(ctx context.Context, addr string) error {
	s := celeris.New(celeris.Config{
		Addr:            addr,
		TrustedProxies:  []string{"10.0.0.0/8", "127.0.0.0/8"},
		ShutdownTimeout: 20 * time.Second,
	})
	s.Use(healthcheck.New(healthcheck.Config{
		ReadyChecker: func(c *celeris.Context) bool { return true },
	}))
	s.GET("/ip", func(c *celeris.Context) error {
		return c.String(200, "%s", c.ClientIP())
	})
	return s.StartWithContext(ctx)
}

// docs:end production

// Production is production, for the tests.
var Production = production
