// Package performance holds the examples of the performance page.
package performance

import (
	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/pprof"
)

// docs:start pprof

func profiled(s *celeris.Server) {
	// Async runs the handler on a goroutine of its own, so a long profile
	// does not hold the event loop that read the request.
	s.GET("/debug/pprof/*p", pprof.New()).Async()
}

// docs:end pprof

// Profiled is profiled, for the tests.
var Profiled = profiled
