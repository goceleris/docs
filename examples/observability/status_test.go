package observability_test

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/logger"
	"github.com/goceleris/docs/examples/harness"
)

// "When a handler returns an error and has sent nothing, the entry has the
// status of that error, or 500. A custom error handler that sends another
// status does not change the entry."
func TestLoggedStatusOfAnError(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		for _, tc := range []struct {
			name    string
			path    string
			handler celeris.HandlerFunc
			onError bool
			client  int
			entry   string
		}{
			{"plain error", "/plain", func(*celeris.Context) error { return errors.New("failed") }, false, 500, "500"},
			{"HTTPError", "/http", func(*celeris.Context) error { return celeris.NewHTTPError(404, "gone") }, false, 404, "404"},
			{"custom error handler", "/custom", func(*celeris.Context) error { return errors.New("failed") }, true, 418, "500"},
			{"sent first", "/sent", func(c *celeris.Context) error {
				_ = c.String(202, "queued")
				return errors.New("failed")
			}, false, 202, "202"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				rec := &recorded{}
				addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
					s.Use(logger.New(logger.Config{Output: slog.New(rec)}))
					if tc.onError {
						s.OnError(func(c *celeris.Context, err error) { _ = c.String(418, "teapot") })
					}
					s.GET(tc.path, tc.handler)
				})
				got := harness.Do(t, addr, "GET", tc.path)
				if got.Status != tc.client {
					t.Errorf("the client got %d, want %d", got.Status, tc.client)
				}
				if entry := rec.last(t); entry["status"] != tc.entry {
					t.Errorf("the entry has status %q, want %q", entry["status"], tc.entry)
				}
			})
		}
	})
}
