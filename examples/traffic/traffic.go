// Package traffic holds the examples of the traffic middleware page.
package traffic

import (
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/bodylimit"
	"github.com/goceleris/celeris/middleware/circuitbreaker"
	"github.com/goceleris/celeris/middleware/idempotency"
	"github.com/goceleris/celeris/middleware/ratelimit"
	"github.com/goceleris/celeris/middleware/singleflight"
	"github.com/goceleris/celeris/middleware/timeout"
)

// docs:start ratelimit

func limited(s *celeris.Server) {
	s.Use(ratelimit.New(ratelimit.Config{RPS: 1, Burst: 3}))
}

// docs:end ratelimit

// docs:start breaker

func protected(s *celeris.Server) {
	s.Use(circuitbreaker.New(circuitbreaker.Config{
		Threshold:      0.5,
		MinRequests:    4,
		CooldownPeriod: time.Second,
	}))
}

// docs:end breaker

// docs:start timeout

func bounded(s *celeris.Server) {
	s.Use(timeout.New(timeout.Config{Timeout: 100 * time.Millisecond}))
	s.GET("/slow", func(c *celeris.Context) error {
		select {
		case <-time.After(2 * time.Second):
			return c.String(200, "done")
		case <-c.Context().Done():
			return c.Context().Err() // the deadline passed
		}
	})
}

// docs:end timeout

// docs:start bodylimit

func capped(s *celeris.Server) {
	s.Use(bodylimit.New(bodylimit.Config{Limit: "1KB"}))
}

// docs:end bodylimit

// docs:start singleflight

func coalesced(s *celeris.Server, load func() string) {
	s.GET("/report", singleflight.New(), func(c *celeris.Context) error {
		return c.String(200, "%s", load())
	}).Async() // the waiters need a goroutine each, not one event loop
}

// docs:end singleflight

// docs:start idempotency

func once(s *celeris.Server) {
	s.Use(idempotency.New(idempotency.Config{TTL: time.Hour}))
}

// docs:end idempotency

// The functions above, for the tests.
var (
	Limited   = limited
	Protected = protected
	Bounded   = bounded
	Capped    = capped
	Coalesced = coalesced
	Once      = once
)
