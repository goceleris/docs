// Package observability holds the examples of the observability page.
package observability

import (
	"log/slog"
	"time"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/logger"
	"github.com/goceleris/celeris/middleware/metrics"
	"github.com/goceleris/celeris/middleware/otel"
	"github.com/goceleris/celeris/middleware/requestid"
	"github.com/goceleris/celeris/observe"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// docs:start collector

func requests(s *celeris.Server) (uint64, uint64, int64) {
	snap := s.Collector().Snapshot() // nil Collector if DisableMetrics is set
	return snap.RequestsTotal, snap.ErrorsTotal, snap.ActiveConns
}

// docs:end collector

// docs:start logs

func logRequests(s *celeris.Server, log *slog.Logger) {
	s.Use(requestid.New())
	s.Use(logger.New(logger.Config{
		Output:   log,
		LogRoute: true,
		Fields: func(c *celeris.Context, _ time.Duration) []slog.Attr {
			id := requestid.FromContext(c)
			return []slog.Attr{slog.String("request_id", id)}
		},
	}))
}

// docs:end logs

// docs:start prometheus

func serveMetrics(s *celeris.Server) {
	s.Use(metrics.New(metrics.Config{Path: "/metrics"}))
}

// docs:end prometheus

// docs:start otel

func traceRequests(s *celeris.Server, tracers trace.TracerProvider) {
	s.Use(otel.New(otel.Config{
		TracerProvider: tracers,
		Propagators:    propagation.TraceContext{}, // read the caller's trace
	}))
}

// docs:end otel

// The functions above, for the tests.
var (
	Requests      = requests
	LogRequests   = logRequests
	ServeMetrics  = serveMetrics
	TraceRequests = traceRequests
	_             observe.Snapshot
)
