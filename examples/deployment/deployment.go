// Package deployment holds the examples of the deployment page.
package deployment

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/healthcheck"
)

// docs:start production

func production(
	ctx context.Context, addr string, proxies []string, notice time.Duration,
) error {
	var draining atomic.Bool
	s := celeris.New(celeris.Config{
		Addr:            addr,
		TrustedProxies:  proxies,
		ShutdownTimeout: 20 * time.Second,
	})
	s.Use(healthcheck.New(healthcheck.Config{
		ReadyChecker: func(c *celeris.Context) bool { return !draining.Load() },
	}))
	s.GET("/whoami", func(c *celeris.Context) error {
		return c.String(200, "ip=%s host=%s", c.ClientIP(), c.Host())
	})

	stopping, stop := context.WithCancel(context.Background())
	defer stop()
	go func() {
		<-ctx.Done()         // the signal arrived
		draining.Store(true) // /readyz answers 503 from now on
		time.Sleep(notice)   // the balancer notices and stops sending
		stop()               // now drain
	}()
	return s.StartWithContext(stopping)
}

// docs:end production

// Production is production, for the tests.
var Production = production
